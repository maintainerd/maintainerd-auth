package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer ok.Close()
	draining := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer draining.Close()

	assert.NoError(t, runHealthcheck([]string{ok.URL, ok.URL}))
	assert.Error(t, runHealthcheck([]string{ok.URL, draining.URL}), "a 503 is unhealthy")
	assert.Error(t, runHealthcheck([]string{"http://127.0.0.1:1/"}), "nothing listening is unhealthy")
}
