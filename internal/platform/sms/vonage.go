package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

// vonageEndpoint is a variable so a test can stand in for it.
var vonageEndpoint = "https://rest.nexmo.com/sms/json"

type vonageProvider struct {
	apiKey    string
	apiSecret string
	from      string
}

func newVonageProvider(cfg ProviderConfig) Provider {
	return &vonageProvider{
		apiKey:    cfg.VonageAPIKey,
		apiSecret: cfg.VonageAPISecret,
		from:      cfg.VonageFrom,
	}
}

func (p *vonageProvider) Send(ctx context.Context, to, body string) error {
	ctx, span := otel.Tracer("sms").Start(ctx, "vonage.send")
	defer span.End()

	payload := map[string]string{
		"api_key":    p.apiKey,
		"api_secret": p.apiSecret,
		"to":         strings.TrimPrefix(to, "+"),
		"from":       p.from,
		"text":       body,
	}
	raw, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, vonageEndpoint, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("vonage: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "vonage send failed")
		return fmt.Errorf("vonage: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 {
		err := fmt.Errorf("vonage: unexpected status %d", resp.StatusCode)
		span.RecordError(err)
		span.SetStatus(codes.Error, "vonage send failed")
		return err
	}
	// Vonage answers 200 for a refused message too and says so in the body.
	if err := vonageRefusal(resp.Body); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "vonage send failed")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func vonageRefusal(body io.Reader) error {
	var answer struct {
		Messages []struct {
			Status    string `json:"status"`
			ErrorText string `json:"error-text"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&answer); err != nil {
		return fmt.Errorf("vonage: read answer: %w", err)
	}
	if len(answer.Messages) == 0 {
		return errors.New("vonage: the answer names no message")
	}
	for _, m := range answer.Messages {
		if m.Status != "0" {
			return fmt.Errorf("vonage: refused with status %s: %s", m.Status, m.ErrorText)
		}
	}
	return nil
}
