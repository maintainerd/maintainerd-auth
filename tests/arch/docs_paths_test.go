package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoPath matches a backticked repository path such as `internal/app/app.go`
// or `cmd/server/workers.go:31-38`; the line suffix is dropped.
var repoPath = regexp.MustCompile("`((?:internal|cmd|docs|tests)/[A-Za-z0-9_./-]+?)(?::[0-9][0-9,-]*)?`")

// R27 / ARC-015: every repository path the contributing docs cite exists, so
// the canonical-pattern docs cannot point readers at code that moved or never
// existed.
func TestContributingDocsCiteExistingPaths(t *testing.T) {
	root := repoRoot(t)
	docs, err := filepath.Glob(filepath.Join(root, "docs", "contributing", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		body, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			for _, m := range repoPath.FindAllStringSubmatch(line, -1) {
				p := strings.TrimSuffix(m[1], "/")
				if strings.ContainsAny(p, "*<>{}") {
					continue // a pattern, not a path
				}
				if _, err := os.Stat(filepath.Join(root, p)); err != nil {
					t.Errorf("%s:%d cites %s, which does not exist", filepath.Base(doc), i+1, p)
				}
			}
		}
	}
}
