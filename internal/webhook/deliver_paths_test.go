package webhook

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Fakes and helpers
// ---------------------------------------------------------------------------

type attemptCall struct {
	id           int64
	attemptCount int
	status       *int
	summary      string
	errReason    string
	next         *time.Time
	finalStatus  string
}

type deadLetterCall struct {
	id     int64
	reason string
}

// fakeHistoryRepo records every state transition. It is safe for the
// concurrent first-attempt fan-out in DeliverToWebhooks.
type fakeHistoryRepo struct {
	DeliveryHistoryRepository

	mu            sync.Mutex
	created       []DeliveryHistory
	attempts      []attemptCall
	deadLetters   []deadLetterCall
	pendingDLArgs []deadLetterCall

	createErr     error
	pending       []DeliveryHistory
	pendingErr    error
	pendingDLRows int64
	pendingDLErr  error
}

func (f *fakeHistoryRepo) Create(_ context.Context, h *DeliveryHistory) (*DeliveryHistory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return nil, f.createErr
	}
	cp := *h
	cp.DeliveryHistoryID = int64(100 + len(f.created))
	cp.DeliveryHistoryUUID = uuid.New()
	f.created = append(f.created, cp)
	return &cp, nil
}

func (f *fakeHistoryRepo) UpdateAttempt(_ context.Context, id int64, attemptCount int, status *int, summary, errReason string, next *time.Time, finalStatus string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts = append(f.attempts, attemptCall{id, attemptCount, status, summary, errReason, next, finalStatus})
	return nil
}

func (f *fakeHistoryRepo) MoveToDeadLetter(_ context.Context, id int64, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deadLetters = append(f.deadLetters, deadLetterCall{id, reason})
	return nil
}

func (f *fakeHistoryRepo) DeadLetterPendingByEndpoint(_ context.Context, endpointID int64, reason string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pendingDLArgs = append(f.pendingDLArgs, deadLetterCall{endpointID, reason})
	return f.pendingDLRows, f.pendingDLErr
}

func (f *fakeHistoryRepo) FindPendingRetries(context.Context) ([]DeliveryHistory, error) {
	return f.pending, f.pendingErr
}

// endpointCalls records the endpoint-counter side effects of a delivery.
type endpointCalls struct {
	mu          sync.Mutex
	resets      []int64
	increments  []int64
	quarantines []int64
	triggered   []int64
}

func (c *endpointCalls) repo(failures int, incErr, quarantineErr error) *mockWebhookEndpointRepo {
	return &mockWebhookEndpointRepo{
		resetFailuresFn: func(id int64) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.resets = append(c.resets, id)
			return nil
		},
		incrementFailuresFn: func(id int64) (int, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.increments = append(c.increments, id)
			return failures, incErr
		},
		quarantineFn: func(id int64) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.quarantines = append(c.quarantines, id)
			return quarantineErr
		},
		updateLastTriggeredFn: func(id int64, _ time.Time) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.triggered = append(c.triggered, id)
			return nil
		},
	}
}

type mockOutboxRepo struct {
	event.OutboxRepository
	findByEventIDFn func(uuid.UUID) (*event.Outbox, error)
	calls           int
}

func (m *mockOutboxRepo) FindByEventID(_ context.Context, id uuid.UUID) (*event.Outbox, error) {
	m.calls++
	return m.findByEventIDFn(id)
}

type stubPublicIDs struct{ tenant uuid.UUID }

func (s stubPublicIDs) TenantUUIDByID(context.Context, int64) (uuid.UUID, bool) {
	return s.tenant, true
}

func (s stubPublicIDs) UserUUIDByID(context.Context, int64) (uuid.UUID, bool) {
	return uuid.Nil, false
}

var testPublicIDs = stubPublicIDs{tenant: testTenantUUID}

// receivedRequest is what the fake receiver saw.
type receivedRequest struct {
	header http.Header
}

// receiver is an httptest TLS server standing in for a webhook endpoint. The
// production SafeDeliveryClient is used with only its dial and TLS server name
// pointed at the local server (as in deliver_timeout_test.go), so the SSRF
// checks run unchanged against a public IP literal URL.
type receiver struct {
	URL string

	mu       sync.Mutex
	requests []receivedRequest
}

func (r *receiver) received() []receivedRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]receivedRequest(nil), r.requests...)
}

func newReceiver(t *testing.T, status int) *receiver {
	t.Helper()
	rcv := &receiver{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rcv.mu.Lock()
		rcv.requests = append(rcv.requests, receivedRequest{header: r.Header.Clone()})
		rcv.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	transport := SafeDeliveryClient.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, u.Host)
	}
	transport.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	transport.TLSClientConfig.ServerName = "example.com" // a name in the test certificate
	orig := SafeDeliveryClient
	SafeDeliveryClient = &http.Client{Transport: transport, CheckRedirect: orig.CheckRedirect}
	t.Cleanup(func() { SafeDeliveryClient = orig })

	rcv.URL = "https://93.184.216.34:" + u.Port() + "/hook"
	return rcv
}

func encryptedTestSecret(t *testing.T, plaintext string, tenantID int64) string {
	t.Helper()
	enc, err := crypto.EncryptAtRest(plaintext, crypto.AtRestContext(crypto.PurposeWebhookSecret, tenantID))
	require.NoError(t, err)
	return enc
}

// requireAAD makes decryption fail unless the caller passes the AAD the secret
// was sealed under, mirroring production k2 at-rest encryption (TestMain's
// stand-in ignores the AAD).
func requireAAD(t *testing.T, want string) {
	t.Helper()
	orig := crypto.DecryptAtRest
	crypto.DecryptAtRest = func(ciphertext, aad string) (string, error) {
		if aad != want {
			return "", fmt.Errorf("aad mismatch: got %q", aad)
		}
		return orig(ciphertext, aad)
	}
	t.Cleanup(func() { crypto.DecryptAtRest = orig })
}

func testOutbox(tenantID int64) *event.Outbox {
	return &event.Outbox{
		EventID:   uuid.New(),
		EventType: "user.created",
		TenantID:  tenantID,
		Payload:   []byte(`{"k":"v"}`),
	}
}

// ---------------------------------------------------------------------------
// attemptOnce
// ---------------------------------------------------------------------------

func TestAttemptOnce_Outcomes(t *testing.T) {
	const secret = "s3cret"
	newEP := func(t *testing.T, rcvURL string, maxRetries int) *WebhookEndpoint {
		return &WebhookEndpoint{
			WebhookEndpointID: 42,
			TenantID:          testTenantID,
			URL:               rcvURL,
			SecretEncrypted:   encryptedTestSecret(t, secret, testTenantID),
			MaxRetries:        maxRetries,
			TimeoutSeconds:    5,
		}
	}

	t.Run("success records success and resets the failure counter", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusNoContent)
		ep := newEP(t, rcv.URL, 3)
		eventID := uuid.New()
		history := &DeliveryHistory{DeliveryHistoryID: 7, DeliveryHistoryUUID: uuid.New(), AttemptCount: 1}
		hist := &fakeHistoryRepo{}
		calls := &endpointCalls{}
		body := []byte(`{"hello":"world"}`)

		attemptOnce(context.Background(), ep, eventID, "user.created", body, history, hist, calls.repo(0, nil, nil))

		require.Len(t, hist.attempts, 1)
		got := hist.attempts[0]
		assert.Equal(t, int64(7), got.id)
		assert.Equal(t, 2, got.attemptCount)
		require.NotNil(t, got.status)
		assert.Equal(t, http.StatusNoContent, *got.status)
		assert.Equal(t, "HTTP 204", got.summary)
		assert.Empty(t, got.errReason)
		assert.Nil(t, got.next)
		assert.Equal(t, "success", got.finalStatus)
		assert.Empty(t, hist.deadLetters)
		assert.Equal(t, []int64{42}, calls.resets)
		assert.Empty(t, calls.increments)

		reqs := rcv.received()
		require.Len(t, reqs, 1)
		h := reqs[0].header
		assert.Equal(t, "application/json", h.Get("Content-Type"))
		assert.Equal(t, "user.created", h.Get("X-Maintainerd-Event"))
		assert.Equal(t, eventID.String(), h.Get("X-Maintainerd-Event-Id"))
		assert.Equal(t, history.DeliveryHistoryUUID.String(), h.Get("X-Maintainerd-Delivery"))
		assert.Equal(t, "2", h.Get("X-Maintainerd-Attempt"))
		ts, err := strconv.ParseInt(h.Get("X-Maintainerd-Timestamp"), 10, 64)
		require.NoError(t, err)
		assert.Equal(t, computeWebhookSignature(secret, ts, body), h.Get("X-Maintainerd-Signature-256"),
			"signed with the decrypted secret over timestamp.body")
	})

	t.Run("retryable failure reschedules with backoff", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusInternalServerError)
		ep := newEP(t, rcv.URL, 3)
		history := &DeliveryHistory{DeliveryHistoryID: 8, DeliveryHistoryUUID: uuid.New(), AttemptCount: 0}
		hist := &fakeHistoryRepo{}
		calls := &endpointCalls{}

		before := time.Now().UTC()
		attemptOnce(context.Background(), ep, uuid.New(), "user.created", []byte(`{}`), history, hist, calls.repo(0, nil, nil))

		require.Len(t, hist.attempts, 1)
		got := hist.attempts[0]
		assert.Equal(t, int64(8), got.id)
		assert.Equal(t, 1, got.attemptCount)
		require.NotNil(t, got.status, "the list shows what the receiver answered")
		assert.Equal(t, http.StatusInternalServerError, *got.status)
		assert.Equal(t, "HTTP 500", got.summary)
		assert.Equal(t, "unexpected status 500", got.errReason)
		assert.Equal(t, "pending", got.finalStatus)
		require.NotNil(t, got.next)
		// attempt 1 backs off by [500ms, 1s].
		assert.False(t, got.next.Before(before.Add(500*time.Millisecond)))
		assert.False(t, got.next.After(time.Now().UTC().Add(time.Second)))
		assert.Empty(t, hist.deadLetters)
		assert.Empty(t, calls.resets)
		assert.Empty(t, calls.increments, "a retryable failure is not counted against the endpoint")
	})

	exhausted := []struct {
		name            string
		failures        int
		incErr          error
		quarantineErr   error
		pendingRows     int64
		pendingErr      error
		wantQuarantine  bool
		wantPendingDead bool
	}{
		{name: "below quarantine threshold", failures: 1},
		{name: "increment error stops before quarantine", failures: 0, incErr: errors.New("db down")},
		{name: "threshold reached quarantines and dead-letters pending", failures: quarantineThreshold, pendingRows: 2, wantQuarantine: true, wantPendingDead: true},
		{name: "threshold reached with no orphaned pending rows", failures: quarantineThreshold + 1, wantQuarantine: true, wantPendingDead: true},
		{name: "dead-lettering pending rows fails", failures: quarantineThreshold, pendingErr: errors.New("db down"), wantQuarantine: true, wantPendingDead: true},
		{name: "quarantine error skips dead-lettering pending rows", failures: quarantineThreshold, quarantineErr: errors.New("db down"), wantQuarantine: true},
	}
	for _, tc := range exhausted {
		t.Run("attempts exhausted: "+tc.name, func(t *testing.T) {
			rcv := newReceiver(t, http.StatusBadGateway)
			ep := newEP(t, rcv.URL, 0) // the first attempt is the last
			history := &DeliveryHistory{DeliveryHistoryID: 9, DeliveryHistoryUUID: uuid.New()}
			hist := &fakeHistoryRepo{pendingDLRows: tc.pendingRows, pendingDLErr: tc.pendingErr}
			calls := &endpointCalls{}

			attemptOnce(context.Background(), ep, uuid.New(), "user.created", []byte(`{}`), history, hist, calls.repo(tc.failures, tc.incErr, tc.quarantineErr))

			require.Len(t, hist.attempts, 1)
			got := hist.attempts[0]
			assert.Equal(t, "dead_letter", got.finalStatus)
			assert.Equal(t, 1, got.attemptCount, "the last attempt is counted too")
			assert.Equal(t, "unexpected status 502", got.errReason)
			assert.Nil(t, got.next, "no reschedule once attempts are exhausted")
			assert.Equal(t, []int64{42}, calls.increments)
			assert.Empty(t, calls.resets)
			if tc.wantQuarantine {
				assert.Equal(t, []int64{42}, calls.quarantines)
			} else {
				assert.Empty(t, calls.quarantines)
			}
			if tc.wantPendingDead {
				assert.Equal(t, []deadLetterCall{{42, "Stopped: the webhook was quarantined after too many failed deliveries"}}, hist.pendingDLArgs)
			} else {
				assert.Empty(t, hist.pendingDLArgs)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// jitteredBackoff
// ---------------------------------------------------------------------------

func TestJitteredBackoff(t *testing.T) {
	cases := []struct {
		attempt int
		base    time.Duration
	}{
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{4, 8 * time.Second},
		{5, 16 * time.Second},
		{6, 32 * time.Second},
		{7, webhookMaxBackoff},  // 64s capped to 60s
		{20, webhookMaxBackoff}, // shift capped, then value capped
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("attempt %d stays within [base/2, base]", tc.attempt), func(t *testing.T) {
			// rand is unseeded by design (non-security jitter); assert the bounds
			// over many draws instead of a fixed value.
			for i := 0; i < 500; i++ {
				d := jitteredBackoff(tc.attempt)
				require.GreaterOrEqual(t, d, tc.base/2)
				require.LessOrEqual(t, d, tc.base)
			}
		})
	}

	t.Run("non-positive attempt has no backoff", func(t *testing.T) {
		assert.Equal(t, time.Duration(0), jitteredBackoff(0))
	})
}

// ---------------------------------------------------------------------------
// endpointMatchesEvent
// ---------------------------------------------------------------------------

func TestEndpointMatchesEvent(t *testing.T) {
	ctx := context.Background()

	t.Run("subscribe-all matches without a lookup", func(t *testing.T) {
		looked := false
		repo := &mockWebhookEndpointEventRepo{existsByEndpointAndKeyFn: func(int64, string) (bool, error) {
			looked = true
			return false, nil
		}}
		assert.True(t, endpointMatchesEvent(ctx, WebhookEndpoint{SubscribeAll: true}, repo, "user.created"))
		assert.False(t, looked)
	})

	t.Run("nil subscription repo does not match", func(t *testing.T) {
		assert.False(t, endpointMatchesEvent(ctx, WebhookEndpoint{WebhookEndpointID: 1}, nil, "user.created"))
	})

	for name, tc := range map[string]struct {
		exists bool
		err    error
		want   bool
	}{
		"subscribed event matches":    {exists: true, want: true},
		"unsubscribed event skipped":  {exists: false, want: false},
		"lookup error does not match": {exists: true, err: errors.New("db down"), want: false},
	} {
		t.Run(name, func(t *testing.T) {
			var gotID int64
			var gotKey string
			repo := &mockWebhookEndpointEventRepo{existsByEndpointAndKeyFn: func(id int64, key string) (bool, error) {
				gotID, gotKey = id, key
				return tc.exists, tc.err
			}}
			assert.Equal(t, tc.want, endpointMatchesEvent(ctx, WebhookEndpoint{WebhookEndpointID: 5}, repo, "user.updated"))
			assert.Equal(t, int64(5), gotID)
			assert.Equal(t, "user.updated", gotKey)
		})
	}
}

// ---------------------------------------------------------------------------
// DeliverToWebhooks
// ---------------------------------------------------------------------------

func TestDeliverToWebhooks(t *testing.T) {
	ctx := context.Background()

	t.Run("endpoint lookup error is returned so the relay re-claims", func(t *testing.T) {
		calls := &endpointCalls{}
		epRepo := calls.repo(0, nil, nil)
		epRepo.findActiveByTenantIDFn = func(int64) ([]WebhookEndpoint, error) { return nil, errors.New("db down") }
		hist := &fakeHistoryRepo{}

		err := DeliverToWebhooks(ctx, testOutbox(testTenantID), epRepo, hist, nil, testPublicIDs)

		require.ErrorContains(t, err, "find active endpoints: db down")
		assert.Empty(t, hist.created)
	})

	t.Run("payload build error is returned before any history row", func(t *testing.T) {
		calls := &endpointCalls{}
		epRepo := calls.repo(0, nil, nil)
		epRepo.findActiveByTenantIDFn = func(int64) ([]WebhookEndpoint, error) {
			return []WebhookEndpoint{{WebhookEndpointID: 1, SubscribeAll: true}}, nil
		}
		hist := &fakeHistoryRepo{}

		// No resolver and a non-tenant subject: the tenant UUID cannot be resolved.
		err := DeliverToWebhooks(ctx, testOutbox(testTenantID), epRepo, hist, nil, nil)

		require.ErrorContains(t, err, "resolve tenant uuid")
		assert.Empty(t, hist.created)
		assert.Empty(t, calls.triggered)
	})

	t.Run("fans out to subscribed endpoints only", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		secret := encryptedTestSecret(t, "s", testTenantID)
		mk := func(id int64, all bool) WebhookEndpoint {
			return WebhookEndpoint{WebhookEndpointID: id, TenantID: testTenantID, URL: rcv.URL, SecretEncrypted: secret, SubscribeAll: all, MaxRetries: 3, TimeoutSeconds: 5}
		}
		calls := &endpointCalls{}
		epRepo := calls.repo(0, nil, nil)
		var gotTenant int64
		epRepo.findActiveByTenantIDFn = func(tid int64) ([]WebhookEndpoint, error) {
			gotTenant = tid
			return []WebhookEndpoint{mk(1, true), mk(2, false), mk(3, false), mk(4, false)}, nil
		}
		subs := &mockWebhookEndpointEventRepo{existsByEndpointAndKeyFn: func(id int64, _ string) (bool, error) {
			switch id {
			case 2:
				return true, nil
			case 4:
				return false, errors.New("db down")
			}
			return false, nil
		}}
		hist := &fakeHistoryRepo{}
		outbox := testOutbox(testTenantID)

		require.NoError(t, DeliverToWebhooks(ctx, outbox, epRepo, hist, subs, testPublicIDs))

		assert.Equal(t, testTenantID, gotTenant)
		require.Len(t, hist.created, 2)
		gotEndpoints := []int64{hist.created[0].WebhookEndpointID, hist.created[1].WebhookEndpointID}
		assert.Equal(t, []int64{1, 2}, gotEndpoints)
		for _, c := range hist.created {
			assert.Equal(t, outbox.EventID, c.EventID)
			assert.Equal(t, "user.created", c.EventType)
			assert.Equal(t, testTenantID, c.TenantID)
			assert.Equal(t, 0, c.AttemptCount)
			assert.Equal(t, "pending", c.FinalStatus)
			assert.False(t, c.IsReplay)
		}
		assert.Len(t, rcv.received(), 2)
		assert.ElementsMatch(t, []int64{1, 2}, calls.triggered)
		assert.ElementsMatch(t, []int64{1, 2}, calls.resets)
		require.Len(t, hist.attempts, 2)
		for _, a := range hist.attempts {
			assert.Equal(t, "success", a.finalStatus)
		}
	})

	t.Run("history create error skips that endpoint but succeeds", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		calls := &endpointCalls{}
		epRepo := calls.repo(0, nil, nil)
		epRepo.findActiveByTenantIDFn = func(int64) ([]WebhookEndpoint, error) {
			return []WebhookEndpoint{{WebhookEndpointID: 1, SubscribeAll: true, URL: rcv.URL}}, nil
		}
		hist := &fakeHistoryRepo{createErr: errors.New("db down")}

		require.NoError(t, DeliverToWebhooks(ctx, testOutbox(testTenantID), epRepo, hist, nil, testPublicIDs))

		assert.Empty(t, rcv.received(), "no delivery without a durable history row")
		assert.Empty(t, calls.triggered)
		assert.Empty(t, hist.attempts)
	})
}

// ---------------------------------------------------------------------------
// NewRetryDeliveryFn
// ---------------------------------------------------------------------------

func TestNewRetryDeliveryFn(t *testing.T) {
	ctx := context.Background()
	baseRecord := func() event.DeliveryRetryRecord {
		return event.DeliveryRetryRecord{
			DeliveryHistoryID:   11,
			DeliveryHistoryUUID: uuid.New().String(),
			WebhookEndpointID:   5,
			EventID:             uuid.New().String(),
			EventType:           "user.created",
			TenantID:            testTenantID,
			AttemptCount:        2,
			TimeoutSeconds:      5,
			MaxRetries:          5,
		}
	}

	t.Run("invalid event id is dead-lettered without a lookup", func(t *testing.T) {
		outbox := &mockOutboxRepo{}
		hist := &fakeHistoryRepo{}
		rec := baseRecord()
		rec.EventID = "not-a-uuid"

		err := NewRetryDeliveryFn(outbox, &mockWebhookEndpointRepo{}, hist, testPublicIDs)(ctx, rec)

		require.NoError(t, err)
		assert.Equal(t, []deadLetterCall{{11, "The event id is not valid"}}, hist.deadLetters)
		assert.Zero(t, outbox.calls)
	})

	t.Run("outbox lookup error is returned for a later retry", func(t *testing.T) {
		rec := baseRecord()
		var gotID uuid.UUID
		outbox := &mockOutboxRepo{findByEventIDFn: func(id uuid.UUID) (*event.Outbox, error) {
			gotID = id
			return nil, errors.New("db down")
		}}
		hist := &fakeHistoryRepo{}

		err := NewRetryDeliveryFn(outbox, &mockWebhookEndpointRepo{}, hist, testPublicIDs)(ctx, rec)

		require.EqualError(t, err, "db down")
		assert.Equal(t, rec.EventID, gotID.String())
		assert.Empty(t, hist.deadLetters)
	})

	t.Run("purged outbox event is dead-lettered", func(t *testing.T) {
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return nil, nil }}
		hist := &fakeHistoryRepo{}

		err := NewRetryDeliveryFn(outbox, &mockWebhookEndpointRepo{}, hist, testPublicIDs)(ctx, baseRecord())

		require.NoError(t, err)
		assert.Equal(t, []deadLetterCall{{11, "The event is no longer stored"}}, hist.deadLetters)
	})

	t.Run("payload build error is dead-lettered", func(t *testing.T) {
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return testOutbox(testTenantID), nil }}
		hist := &fakeHistoryRepo{}

		err := NewRetryDeliveryFn(outbox, &mockWebhookEndpointRepo{}, hist, nil)(ctx, baseRecord())

		require.NoError(t, err)
		assert.Equal(t, []deadLetterCall{{11, "The event could not be prepared for sending"}}, hist.deadLetters)
	})

	t.Run("delivers with the record's endpoint and tenant-bound secret", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		const tenant int64 = 7
		requireAAD(t, crypto.AtRestContext(crypto.PurposeWebhookSecret, tenant))
		rec := baseRecord()
		rec.TenantID = tenant
		rec.URL = rcv.URL
		rec.SecretEncrypted = encryptedTestSecret(t, "s3cret", tenant)
		ob := testOutbox(tenant)
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return ob, nil }}
		hist := &fakeHistoryRepo{}
		calls := &endpointCalls{}

		err := NewRetryDeliveryFn(outbox, calls.repo(0, nil, nil), hist, testPublicIDs)(ctx, rec)

		require.NoError(t, err)
		assert.Empty(t, hist.deadLetters, "the secret must decrypt under the record's tenant")
		require.Len(t, hist.attempts, 1)
		assert.Equal(t, int64(11), hist.attempts[0].id)
		assert.Equal(t, 3, hist.attempts[0].attemptCount)
		assert.Equal(t, "success", hist.attempts[0].finalStatus)
		assert.Equal(t, []int64{5}, calls.resets)
		reqs := rcv.received()
		require.Len(t, reqs, 1)
		assert.Equal(t, rec.DeliveryHistoryUUID, reqs[0].header.Get("X-Maintainerd-Delivery"))
		assert.Equal(t, rec.EventID, reqs[0].header.Get("X-Maintainerd-Event-Id"))
		assert.Equal(t, "3", reqs[0].header.Get("X-Maintainerd-Attempt"))
	})
}

// ---------------------------------------------------------------------------
// NewReplayFn
// ---------------------------------------------------------------------------

func TestNewReplayFn(t *testing.T) {
	ctx := context.Background()
	ep := WebhookEndpoint{WebhookEndpointID: 3, TenantID: testTenantID, MaxRetries: 0, TimeoutSeconds: 5}

	t.Run("outbox lookup error is returned", func(t *testing.T) {
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return nil, errors.New("db down") }}
		hist := &fakeHistoryRepo{}

		err := NewReplayFn(outbox, hist, &mockWebhookEndpointRepo{}, testPublicIDs)(ctx, ep, uuid.New(), true)

		require.EqualError(t, err, "db down")
		assert.Empty(t, hist.created)
	})

	t.Run("unknown event is not found", func(t *testing.T) {
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return nil, nil }}
		hist := &fakeHistoryRepo{}
		id := uuid.New()

		err := NewReplayFn(outbox, hist, &mockWebhookEndpointRepo{}, testPublicIDs)(ctx, ep, id, true)

		require.EqualError(t, err, "event "+id.String()+" not found")
		assert.Empty(t, hist.created)
	})

	t.Run("another tenant's event is not found and not delivered", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		foreign := testOutbox(testTenantID + 1)
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return foreign, nil }}
		hist := &fakeHistoryRepo{}
		e := ep
		e.URL = rcv.URL

		err := NewReplayFn(outbox, hist, &mockWebhookEndpointRepo{}, testPublicIDs)(ctx, e, foreign.EventID, true)

		require.EqualError(t, err, "event "+foreign.EventID.String()+" not found")
		assert.Empty(t, hist.created)
		assert.Empty(t, rcv.received())
	})

	t.Run("payload build error is returned", func(t *testing.T) {
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return testOutbox(testTenantID), nil }}
		hist := &fakeHistoryRepo{}

		err := NewReplayFn(outbox, hist, &mockWebhookEndpointRepo{}, nil)(ctx, ep, uuid.New(), true)

		require.ErrorContains(t, err, "resolve tenant uuid")
		assert.Empty(t, hist.created)
	})

	t.Run("history create error is returned before delivery", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return testOutbox(testTenantID), nil }}
		hist := &fakeHistoryRepo{createErr: errors.New("db down")}
		e := ep
		e.URL = rcv.URL

		err := NewReplayFn(outbox, hist, &mockWebhookEndpointRepo{}, testPublicIDs)(ctx, e, uuid.New(), true)

		require.EqualError(t, err, "db down")
		assert.Empty(t, rcv.received())
	})

	t.Run("records a replay row and delivers it", func(t *testing.T) {
		rcv := newReceiver(t, http.StatusOK)
		ob := testOutbox(testTenantID)
		outbox := &mockOutboxRepo{findByEventIDFn: func(uuid.UUID) (*event.Outbox, error) { return ob, nil }}
		hist := &fakeHistoryRepo{}
		calls := &endpointCalls{}
		e := ep
		e.URL = rcv.URL
		e.SecretEncrypted = encryptedTestSecret(t, "s", testTenantID)

		err := NewReplayFn(outbox, hist, calls.repo(0, nil, nil), testPublicIDs)(ctx, e, ob.EventID, true)

		require.NoError(t, err)
		require.Len(t, hist.created, 1)
		c := hist.created[0]
		assert.Equal(t, int64(3), c.WebhookEndpointID)
		assert.Equal(t, ob.EventID, c.EventID)
		assert.Equal(t, ob.EventType, c.EventType)
		assert.Equal(t, testTenantID, c.TenantID)
		assert.Equal(t, "pending", c.FinalStatus)
		assert.True(t, c.IsReplay)
		require.Len(t, hist.attempts, 1)
		assert.Equal(t, c.DeliveryHistoryID, hist.attempts[0].id)
		assert.Equal(t, "success", hist.attempts[0].finalStatus)
		reqs := rcv.received()
		require.Len(t, reqs, 1)
		assert.Equal(t, c.DeliveryHistoryUUID.String(), reqs[0].header.Get("X-Maintainerd-Delivery"))
	})
}

// ---------------------------------------------------------------------------
// NewDeliveryRetrier / FindPendingRetries
// ---------------------------------------------------------------------------

func TestDeliveryRetrier_FindPendingRetries(t *testing.T) {
	ctx := context.Background()

	t.Run("history error is returned", func(t *testing.T) {
		hist := &fakeHistoryRepo{pendingErr: errors.New("db down")}

		recs, err := NewDeliveryRetrier(hist, &mockWebhookEndpointRepo{}).FindPendingRetries(ctx)

		require.EqualError(t, err, "db down")
		assert.Nil(t, recs)
	})

	t.Run("joins active endpoints and skips the rest", func(t *testing.T) {
		mkHist := func(id, epID int64) DeliveryHistory {
			return DeliveryHistory{
				DeliveryHistoryID: id, DeliveryHistoryUUID: uuid.New(), WebhookEndpointID: epID,
				EventID: uuid.New(), EventType: "user.created", TenantID: testTenantID, AttemptCount: 2,
			}
		}
		active := mkHist(1, 10)
		hist := &fakeHistoryRepo{pending: []DeliveryHistory{
			active,
			mkHist(2, 20), // lookup error
			mkHist(3, 30), // endpoint gone
			mkHist(4, 40), // quarantined
		}}
		var looked []any
		epRepo := &mockWebhookEndpointRepo{findByIDFn: func(id any) (*WebhookEndpoint, error) {
			looked = append(looked, id)
			switch id {
			case int64(10):
				return &WebhookEndpoint{Status: shared.StatusActive, URL: "https://hooks.example.com", SecretEncrypted: "enc", TimeoutSeconds: 9, MaxRetries: 4}, nil
			case int64(20):
				return nil, errors.New("db down")
			case int64(40):
				return &WebhookEndpoint{Status: "quarantined"}, nil
			}
			return nil, nil
		}}

		recs, err := NewDeliveryRetrier(hist, epRepo).FindPendingRetries(ctx)

		require.NoError(t, err)
		assert.Equal(t, []any{int64(10), int64(20), int64(30), int64(40)}, looked)
		assert.Equal(t, []event.DeliveryRetryRecord{{
			DeliveryHistoryID:   1,
			DeliveryHistoryUUID: active.DeliveryHistoryUUID.String(),
			WebhookEndpointID:   10,
			EventID:             active.EventID.String(),
			EventType:           "user.created",
			TenantID:            testTenantID,
			AttemptCount:        2,
			URL:                 "https://hooks.example.com",
			SecretEncrypted:     "enc",
			TimeoutSeconds:      9,
			MaxRetries:          4,
		}}, recs)
	})

	t.Run("no pending rows yields an empty slice", func(t *testing.T) {
		recs, err := NewDeliveryRetrier(&fakeHistoryRepo{}, &mockWebhookEndpointRepo{}).FindPendingRetries(ctx)

		require.NoError(t, err)
		assert.NotNil(t, recs)
		assert.Empty(t, recs)
	})
}
