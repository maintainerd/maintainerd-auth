package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-022: JSON bodies get the small global budget; only the multipart upload
// route gets the upload cap (its handler then applies its own 2 MiB limit).
func TestRequestSizeLimitMiddleware_PerRouteBudget(t *testing.T) {
	body := bytes.Repeat([]byte("a"), 2<<20)
	read := func(path string) error {
		var readErr error
		h := RequestSizeLimitMiddleware(1 << 20)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, readErr = io.ReadAll(r.Body)
		}))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
		return readErr
	}

	var tooLarge *http.MaxBytesError
	assert.True(t, errors.As(read("/api/v1/login"), &tooLarge), "a 2 MiB JSON body must be cut off at 1 MiB")
	assert.NoError(t, read("/api/v1/profiles/abc/picture"), "the upload route keeps its larger cap")
}
