package sms

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What a tenant saves has to reach the provider it chose (PLT-065).
func TestProviderConfig(t *testing.T) {
	stored := &Config{AccountSID: "key", FromNumber: "+15550001111", SenderID: "Acme", Region: "ap-southeast-1"}
	with := func(provider string, change func(*Config)) ProviderConfig {
		c := *stored
		c.Provider = provider
		if change != nil {
			change(&c)
		}
		return providerConfig(&c, "secret")
	}

	assert.Equal(t, ProviderConfig{Provider: "twilio", TwilioSID: "key", TwilioToken: "secret", TwilioFrom: "+15550001111"}, with("twilio", nil))
	assert.Equal(t, ProviderConfig{Provider: "sns", SNSRegion: "ap-southeast-1", SNSAccessKey: "key", SNSSecretKey: "secret", SNSSenderID: "Acme"}, with("sns", nil))
	assert.Equal(t, ProviderConfig{Provider: "vonage", VonageAPIKey: "key", VonageAPISecret: "secret", VonageFrom: "Acme"}, with("vonage", nil))
	assert.Equal(t, "15550001111", with("vonage", func(c *Config) { c.SenderID = "" }).VonageFrom)
}

func TestVonage_ReadsTheAnswer(t *testing.T) {
	answer, sent := "", ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		sent = string(raw)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	endpoint, client := vonageEndpoint, httpClient
	vonageEndpoint, httpClient = server.URL, server.Client()
	t.Cleanup(func() { vonageEndpoint, httpClient = endpoint, client })
	p := newVonageProvider(ProviderConfig{VonageAPIKey: "key", VonageAPISecret: "secret", VonageFrom: "Acme"})

	answer = `{"messages":[{"status":"0"}]}`
	require.NoError(t, p.Send(t.Context(), "+639171234567", "Code 123456"))
	assert.Contains(t, sent, `"to":"639171234567"`)
	assert.Contains(t, sent, `"from":"Acme"`)

	answer = `{"messages":[{"status":"4","error-text":"Bad Credentials"}]}`
	assert.ErrorContains(t, p.Send(t.Context(), "+639171234567", "x"), "Bad Credentials")
	for _, bad := range []string{`{"messages":[]}`, "not json"} {
		answer = bad
		assert.Error(t, p.Send(t.Context(), "+639171234567", "x"))
	}
}

func TestSNS_SignsWithTheStoredKey(t *testing.T) {
	var auth, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		auth, body = r.Header.Get("Authorization"), string(raw)
		_, _ = io.WriteString(w, `<PublishResponse><PublishResult><MessageId>1</MessageId></PublishResult></PublishResponse>`)
	}))
	defer server.Close()
	t.Setenv("AWS_ENDPOINT_URL_SNS", server.URL)
	client := httpClient
	httpClient = server.Client()
	t.Cleanup(func() { httpClient = client })

	p, err := newSNSProvider(t.Context(), ProviderConfig{SNSRegion: "ap-southeast-1", SNSAccessKey: "AKIATEST", SNSSecretKey: "secret", SNSSenderID: "Acme"})
	require.NoError(t, err)
	require.NoError(t, p.Send(t.Context(), "+639171234567", "Code 123456"))
	assert.Contains(t, auth, "Credential=AKIATEST/")
	assert.Contains(t, auth, "/ap-southeast-1/sns/")
	assert.Contains(t, body, "AWS.SNS.SMS.SenderID")
	assert.Contains(t, body, "Transactional")

	plain, ok := p.(*snsProvider)
	require.True(t, ok)
	plain.senderID = ""
	assert.NotContains(t, plain.message("+1", "x").MessageAttributes, "AWS.SNS.SMS.SenderID")
	assert.Equal(t, "+1", aws.ToString(plain.message("+1", "x").PhoneNumber))
	assert.False(t, strings.Contains(auth, "secret"))
}
