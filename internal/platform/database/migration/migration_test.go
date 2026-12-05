package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMigrationChecksum(t *testing.T) {
	m := Migration{"CREATE TABLE a (id INT);", "CREATE INDEX i ON a (id);"}

	t.Run("stable", func(t *testing.T) {
		assert.Equal(t, m.Checksum(), Migration{"CREATE TABLE a (id INT);", "CREATE INDEX i ON a (id);"}.Checksum())
		// Pinned: a change to the hashing scheme would flag every applied
		// migration as drifted on the next boot.
		assert.Equal(t, "f60b1a6e0d3df38437f6c50ff28d5bcb60053d388e168814f05a6b0e117a0893", m.Checksum())
		assert.Len(t, Migration{}.Checksum(), 64)
	})

	t.Run("changed SQL changes the checksum", func(t *testing.T) {
		for name, other := range map[string]Migration{
			"edited text":        {"CREATE TABLE a (id BIGINT);", "CREATE INDEX i ON a (id);"},
			"whitespace":         {"CREATE TABLE a (id INT); ", "CREATE INDEX i ON a (id);"},
			"reordered":          {"CREATE INDEX i ON a (id);", "CREATE TABLE a (id INT);"},
			"dropped statement":  {"CREATE TABLE a (id INT);"},
			"moved boundary":     {"CREATE TABLE a (id INT);CREATE INDEX i ON a (id);"},
			"empty vs one empty": {""},
		} {
			assert.NotEqual(t, m.Checksum(), other.Checksum(), name)
		}
		assert.NotEqual(t, Migration{}.Checksum(), Migration{""}.Checksum())
	})
}
