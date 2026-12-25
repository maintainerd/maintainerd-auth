package event

import (
	"context"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	writeGateCacheTTL         = 30 * time.Second
	writeGateInvalidationChan = "event:gate:invalidate"
	writeGateRefreshInterval  = 25 * time.Second
)

// WriteGate decides whether an integration event should be written to the outbox.
// Resolved from an in-memory cache before opening the transaction.
type WriteGate struct {
	mu                 sync.RWMutex
	activeTypes        map[string]bool
	tenantDisabledKeys map[int64]map[string]bool
	tenantHasListener  map[int64]bool
	lastRefresh        time.Time

	eventTypeRepo       EventTypeRepository
	tenantEventTypeRepo TenantEventTypeRepository
	listenerChecker     ListenerChecker
	eventRouteRepo      EventRouteRepository

	rdb *redis.Client

	ttlOnly bool

	platformFeed PlatformFeed
}

// ListenerChecker checks whether a tenant has any active listener (webhook or broker).
type ListenerChecker interface {
	HasAnyActiveListener(ctx context.Context, tenantID int64) (bool, error)
}

// NewWriteGate creates a WriteGate whose cache Run keeps fresh. Pass nil rdb
// when Redis is unavailable; ShouldEmit then refreshes on its own TTL.
func NewWriteGate(
	eventTypeRepo EventTypeRepository,
	tenantEventTypeRepo TenantEventTypeRepository,
	listenerChecker ListenerChecker,
	eventRouteRepo EventRouteRepository,
	rdb *redis.Client,
) *WriteGate {
	wg := &WriteGate{
		activeTypes:         make(map[string]bool),
		tenantDisabledKeys:  make(map[int64]map[string]bool),
		tenantHasListener:   make(map[int64]bool),
		eventTypeRepo:       eventTypeRepo,
		tenantEventTypeRepo: tenantEventTypeRepo,
		listenerChecker:     listenerChecker,
		eventRouteRepo:      eventRouteRepo,
		rdb:                 rdb,
		ttlOnly:             rdb == nil,
	}
	return wg
}

// Run refreshes the active event types now and on every interval, and resets
// tenant state on each Redis invalidation, until ctx is cancelled.
func (wg *WriteGate) Run(ctx context.Context) {
	if wg.rdb != nil {
		sub := wg.rdb.Subscribe(ctx, writeGateInvalidationChan)
		listening := make(chan struct{})
		go func() { wg.listenInvalidation(ctx, sub.Channel()); close(listening) }()
		defer func() { _ = sub.Close(); <-listening }()
	}

	ticker := time.NewTicker(writeGateRefreshInterval)
	defer ticker.Stop()

	wg.refreshActiveTypes(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			wg.refreshActiveTypes(ctx)
			// Per-tenant state expires on every tick, with or without Redis: a
			// missed pub/sub message (or a writer that never publishes, such
			// as webhook endpoint CRUD) left a tenant stale forever (DAT-009).
			wg.resetTenantState()
		}
	}
}

// listenInvalidation ends when ctx is cancelled or Run closes the subscription.
func (wg *WriteGate) listenInvalidation(ctx context.Context, ch <-chan *redis.Message) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			slog.DebugContext(ctx, "write gate invalidation received", "channel", msg.Channel)
			wg.resetTenantState()
		}
	}
}

// ShouldEmit checks whether an event of the given type for the given tenant
// should be written to the outbox.
func (wg *WriteGate) ShouldEmit(ctx context.Context, eventType string, tenantID int64) bool {
	// The cache fill is process-wide: it must not join, or abort, the emitting
	// mutation's transaction.
	ctx = database.WithoutTx(ctx)
	if wg.needsRefresh() {
		wg.refreshActiveTypes(ctx)
	}
	// The operator's global switch still applies to the feed; a tenant's do not.
	if wg.platformFeed.Carries(eventType) {
		wg.mu.RLock()
		defer wg.mu.RUnlock()
		return wg.activeTypes[eventType]
	}

	wg.ensureTenantState(ctx, tenantID)

	wg.mu.RLock()
	defer wg.mu.RUnlock()

	if !wg.activeTypes[eventType] {
		return false
	}

	if disabled, ok := wg.tenantDisabledKeys[tenantID]; ok {
		if disabled[eventType] {
			return false
		}
	}

	has, ok := wg.tenantHasListener[tenantID]
	if !ok {
		return true
	}
	return has
}

func (wg *WriteGate) ensureTenantState(ctx context.Context, tenantID int64) {
	wg.mu.RLock()
	_, hasListener := wg.tenantHasListener[tenantID]
	_, hasDisabled := wg.tenantDisabledKeys[tenantID]
	wg.mu.RUnlock()

	if hasListener && hasDisabled {
		return
	}

	wg.mu.Lock()
	defer wg.mu.Unlock()

	if _, ok := wg.tenantHasListener[tenantID]; !ok {
		has, err := wg.listenerChecker.HasAnyActiveListener(ctx, tenantID)
		if err != nil {
			// Not cached: ShouldEmit already emits when the state is unknown, and
			// a cached guess outlived the DB error (DAT-009).
			slog.ErrorContext(ctx, "write gate: check tenant listeners failed", "tenant_id", tenantID, "error", err)
		} else {
			wg.tenantHasListener[tenantID] = has
		}
	}

	if _, ok := wg.tenantDisabledKeys[tenantID]; !ok {
		disabledKeys, err := wg.tenantEventTypeRepo.FindDisabledKeysByTenantID(ctx, tenantID)
		if err != nil {
			slog.ErrorContext(ctx, "write gate: load disabled keys failed", "tenant_id", tenantID, "error", err)
		} else {
			disabledMap := make(map[string]bool, len(disabledKeys))
			for _, k := range disabledKeys {
				disabledMap[k] = true
			}
			wg.tenantDisabledKeys[tenantID] = disabledMap
		}
	}
}

// needsRefresh reports whether the TTL-only cache is stale. Reads lastRefresh
// under the read lock to avoid a data race with refreshActiveTypes.
func (wg *WriteGate) needsRefresh() bool {
	if !wg.ttlOnly {
		return false
	}
	wg.mu.RLock()
	defer wg.mu.RUnlock()
	return time.Since(wg.lastRefresh) > writeGateCacheTTL
}

func (wg *WriteGate) refreshActiveTypes(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			slog.WarnContext(ctx, "write gate: refresh active types panicked", "panic", r)
		}
	}()

	active, err := wg.eventTypeRepo.FindAllActive(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "write gate: load active event types failed", "error", err)
		return
	}

	activeMap := make(map[string]bool, len(active))
	for _, et := range active {
		activeMap[et.Key] = true
	}

	wg.mu.Lock()
	wg.activeTypes = activeMap
	wg.lastRefresh = time.Now()
	wg.mu.Unlock()
}

func (wg *WriteGate) resetTenantState() {
	wg.mu.Lock()
	wg.tenantDisabledKeys = make(map[int64]map[string]bool)
	wg.tenantHasListener = make(map[int64]bool)
	wg.mu.Unlock()
}

// WithPlatformFeed makes every type the feed carries pass the per-tenant
// checks, so the broker gets it for every tenant (IAM-032). Call it once,
// before Run.
func (wg *WriteGate) WithPlatformFeed(feed PlatformFeed) *WriteGate {
	wg.platformFeed = feed
	return wg
}

// InvalidateTenant removes cached state for a specific tenant.
func (wg *WriteGate) InvalidateTenant(ctx context.Context, tenantID int64) {
	wg.mu.Lock()
	delete(wg.tenantDisabledKeys, tenantID)
	delete(wg.tenantHasListener, tenantID)
	wg.mu.Unlock()

	if wg.rdb != nil {
		// Best-effort cross-replica invalidation; log failures so a dropped
		// publish (Redis blip) that leaves other replicas stale is visible.
		if err := wg.rdb.Publish(ctx, writeGateInvalidationChan, tenantID).Err(); err != nil {
			slog.ErrorContext(ctx, "write gate: publish invalidation failed", "tenant_id", tenantID, "error", err)
		}
	}
}
