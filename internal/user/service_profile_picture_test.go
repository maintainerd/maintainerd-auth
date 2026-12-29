package user

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

// A conditional request has to be satisfiable from the validator alone.
func TestETagMatches(t *testing.T) {
	assert.True(t, etagMatches(`"abc"`, "abc"))
	assert.True(t, etagMatches(`W/"abc"`, "abc"), "weak validators are still a match")
	assert.True(t, etagMatches(`"other", "abc"`, "abc"), "a list is matched entrywise")
	assert.True(t, etagMatches(`*`, "abc"))
	assert.False(t, etagMatches(`"different"`, "abc"))
	assert.False(t, etagMatches(`"abc"`, ""), "no stored validator can never match")
}
