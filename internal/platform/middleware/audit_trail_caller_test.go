package middleware

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAuditTrail_Caller(t *testing.T) {
	var none *AuditTrail
	none.SetCaller(AuditCaller{Principal: "ignored"}) // a request without a trail
	assert.Nil(t, none.Caller())

	_, trail := WithAuditTrail(context.Background())
	assert.Nil(t, trail.Caller(), "no caller until one is set")
	c := AuditCaller{Transport: "grpc", Method: "/svc/UpdateClient", Principal: "core"}
	trail.SetCaller(c)
	assert.Equal(t, &c, trail.Caller())
}
