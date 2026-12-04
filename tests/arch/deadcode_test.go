package arch

import (
	"strings"
	"testing"
)

// R22 / ARC-018: unused code is deleted, not silenced. No production file may
// suppress staticcheck's unused check.
func TestNoUnusedSuppressions(t *testing.T) {
	for _, f := range parseInternal(t) {
		for _, group := range f.ast.Comments {
			for _, c := range group.List {
				if strings.Contains(c.Text, "lint:ignore U1000") {
					t.Errorf("%s: %q — delete the unused code instead", f.path, c.Text)
				}
			}
		}
	}
}
