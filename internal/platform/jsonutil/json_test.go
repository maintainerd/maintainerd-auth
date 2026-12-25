package jsonutil

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

func TestJSONToMap(t *testing.T) {
	t.Run("nil/empty returns empty map", func(t *testing.T) {
		result := JSONToMap(nil)
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})

	t.Run("invalid JSON returns empty map", func(t *testing.T) {
		result := JSONToMap(datatypes.JSON([]byte("not-json")))
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})

	t.Run("valid JSON returns map", func(t *testing.T) {
		result := JSONToMap(datatypes.JSON([]byte(`{"a":"b"}`)))
		assert.Equal(t, "b", result["a"])
	})

	t.Run("null JSON returns empty map", func(t *testing.T) {
		result := JSONToMap(datatypes.JSON([]byte("null")))
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})
}

func TestValueReaders(t *testing.T) {
	for _, v := range []any{7, int64(7), float64(7), json.Number("7")} {
		assert.Equal(t, 7, Int(v))
	}
	assert.Zero(t, Int("7"), "a mistyped number reads as zero")
	assert.Zero(t, Int(nil))
	assert.True(t, Bool(true))
	assert.False(t, Bool("true"))
	assert.Equal(t, "a", String("a"))
	assert.Empty(t, String(1))
	assert.Equal(t, []string{"a", "b"}, Strings([]string{"a", "b"}))
	assert.Equal(t, []string{"a"}, Strings([]any{"a", 1}))
	assert.Nil(t, Strings("a"))
}
