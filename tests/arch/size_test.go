package arch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// maxFileLines is the R21 file-size ceiling.
const maxFileLines = 1000

// R21 / ARC-013: a source file holds one sub-capability. Files over the
// ceiling are split by capability into service_<entity>_<capability>.go; the
// remaining offenders are listed and may only shrink.
func TestSourceFilesStayUnderTheCeiling(t *testing.T) {
	root := repoRoot(t)
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		data, err := os.ReadFile(filepath.Join(root, f.path))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(data), "\n") > maxFileLines {
			got[f.path] = true
		}
	}
	ratchet(t, "R21 file over 1000 lines", got, oversizedFileAllowList)
}
