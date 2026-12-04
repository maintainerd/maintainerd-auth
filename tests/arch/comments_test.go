package arch

import (
	"path/filepath"
	"strings"
	"testing"
)

// maxCommentLines is the R26 ceiling for one comment block outside doc.go.
const maxCommentLines = 15

// R26 / ARC-021: a code comment states the current rule and why in a few
// lines; a decision goes in docs/adr and the comment links it. Files that still
// carry a longer block are listed and may only shrink.
func TestCommentBlocksStayShort(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if filepath.Base(f.path) == "doc.go" {
			continue
		}
		for _, cg := range f.ast.Comments {
			if cg.Pos() < f.ast.Package { // a package header is package documentation
				continue
			}
			if strings.Count(cg.Text(), "\n") > maxCommentLines {
				got[f.path] = true
				break
			}
		}
	}
	ratchet(t, "R26 comment block over 15 lines", got, longCommentAllowList)
}
