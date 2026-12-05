package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// healthcheckURLs are what the container HEALTHCHECK probes: both API planes'
// readiness and both SPA servers.
var healthcheckURLs = []string{
	"http://localhost:8080/readyz",
	"http://localhost:8081/readyz",
	"http://localhost:3000/",
	"http://localhost:3001/",
}

// runHealthcheck backs `auth healthcheck`, the image HEALTHCHECK. The runtime
// image is distroless (no shell, no curl), so the probe lives in the binary
// (PLT-027). Any error or a 4xx/5xx answer is unhealthy, as `curl -f` was.
func runHealthcheck(urls []string) error {
	client := &http.Client{Timeout: 4 * time.Second}
	for _, u := range urls {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil) // #nosec G107 -- fixed localhost probe URLs
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("%s: %s", u, resp.Status)
		}
	}
	return nil
}
