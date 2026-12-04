package server

import (
	"reflect"
	"testing"
	"time"
)

// ARC-002: a handler that can audit but was never given the logger records
// nothing, silently. Every handler with an auditLogger field must have it set
// by initHandlers; a forgotten SetAuditLogger fails here, not in production.
func TestInitHandlers_WiresTheAuditLoggerIntoEveryAuditingHandler(t *testing.T) {
	h := reflect.ValueOf(initHandlers(&Application{AuditLogger: &captureAuditLogger{}})).Elem()
	checked := 0
	for i := 0; i < h.NumField(); i++ {
		handler := h.Field(i)
		if handler.Kind() != reflect.Ptr || handler.IsNil() || handler.Elem().Kind() != reflect.Struct {
			continue
		}
		logger := handler.Elem().FieldByName("auditLogger")
		if !logger.IsValid() {
			continue
		}
		checked++
		if logger.IsNil() {
			t.Errorf("handlers.%s has no audit logger: add h.%s.SetAuditLogger(al) in initHandlers", h.Type().Field(i).Name, h.Type().Field(i).Name)
		}
	}
	if checked == 0 {
		t.Fatal("found no handler with an auditLogger field; the test is not looking at anything")
	}
}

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
