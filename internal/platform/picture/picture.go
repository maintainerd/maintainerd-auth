// Package picture checks uploaded images before they are stored and served.
package picture

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"

	// Registered for their decoders only: DecodeConfig below establishes what an
	// upload actually IS, rather than believing its Content-Type or extension.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"golang.org/x/image/webp"
)

// MaxBytes caps an uploaded image at 2 MiB. Mirrored by the size checks of the
// tables, so the limit holds for writers that never touch this package.
const MaxBytes = 2 << 20

// maxDimension bounds the declared canvas. A header can claim an enormous image
// in very few bytes; nothing needs to render one this large.
const maxDimension = 8192

// allowedTypes are the raster formats an image may be stored as.
//
// SVG is deliberately absent. It is an XML document that can carry <script> and
// external references, so serving one from this origin would be stored XSS
// against everyone who views it — and unlike the raster formats there is no
// decode step that can establish it is "just an image".
var allowedTypes = map[string]string{
	"png":  "image/png",
	"jpeg": "image/jpeg",
	"webp": "image/webp",
	"gif":  "image/gif",
}

// Picture is a decoded, validated image ready to store or serve.
type Picture struct {
	Data        []byte
	ContentType string
	ETag        string
}

// Decode validates an uploaded image and reports its real type.
//
// The type is established by DECODING the bytes, never from the multipart
// Content-Type or the filename: both are attacker-chosen, and the value is
// echoed back on the serve path, so trusting either would let an uploader pick
// how a browser interprets their bytes.
func Decode(data []byte) (*Picture, error) {
	if len(data) == 0 {
		return nil, apperror.NewValidation("the uploaded file is empty")
	}
	if len(data) > MaxBytes {
		return nil, apperror.NewValidation(fmt.Sprintf("the image is larger than the %d MiB limit", MaxBytes>>20))
	}

	// DecodeConfig reads the header only, so a decompression bomb is refused on
	// its declared dimensions rather than by being expanded first.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		// WebP is not in the standard library's registry; try it explicitly
		// before concluding the bytes are not an image.
		if wcfg, werr := webp.DecodeConfig(bytes.NewReader(data)); werr == nil {
			cfg, format = wcfg, "webp"
		} else {
			return nil, apperror.NewValidation("the file is not a readable PNG, JPEG, WebP or GIF image")
		}
	}

	contentType, ok := allowedTypes[format]
	if !ok {
		return nil, apperror.NewValidation(fmt.Sprintf("%s images are not supported; use PNG, JPEG, WebP or GIF", format))
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, apperror.NewValidation("the image has no dimensions")
	}
	if cfg.Width > maxDimension || cfg.Height > maxDimension {
		return nil, apperror.NewValidation(fmt.Sprintf("the image is larger than %dx%d pixels", maxDimension, maxDimension))
	}

	// A content hash, so the serve endpoint can answer a repeat view with 304
	// instead of re-reading the image. Content-derived rather than a timestamp
	// means re-uploading the same file does not invalidate a cached copy.
	sum := sha256.Sum256(data)
	return &Picture{Data: data, ContentType: contentType, ETag: base64.RawURLEncoding.EncodeToString(sum[:16])}, nil
}
