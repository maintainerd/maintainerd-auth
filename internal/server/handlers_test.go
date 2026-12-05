package server

import (
	"testing"
	"time"
)

func TestStartRESTServer_RequiresAuditLogger(t *testing.T) {
	done := make(chan error, 1)
	go func() { done <- StartRESTServer(&Application{}) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("StartRESTServer returned no error without an audit logger")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StartRESTServer booted without an audit logger")
	}
}
