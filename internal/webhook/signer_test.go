package webhook

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The vector pins the wire format receivers verify against; it was computed
// independently with Python's hmac module.
func TestComputeWebhookSignature(t *testing.T) {
	got := computeWebhookSignature("whsec_test", 1700000000, []byte(`{"a":1}`))
	assert.Equal(t, "sha256=38877139021993b830af32feea6e18a8da83eb2f6e49ee50bd9e4cf4ca4d3789", got)
}
