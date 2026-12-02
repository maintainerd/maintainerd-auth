package valid

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestHandlerRequestDTOsHaveValidate keeps PLT-030 closed: every *RequestDTO a
// REST handler decodes into must declare a Validate method, so "the handler
// calls Validate()" stays a rule reviewers can rely on.
func TestHandlerRequestDTOsHaveValidate(t *testing.T) {
	root := filepath.Join("..", "..") // internal/
	decoded := regexp.MustCompile(`var req (\w+RequestDTO)\b`)
	validate := regexp.MustCompile(`func \(\w+ \*?(\w+RequestDTO)\) Validate\(\)`)

	used := map[string]string{}
	has := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range validate.FindAllSubmatch(src, -1) {
			has[string(m[1])] = true
		}
		if strings.HasPrefix(filepath.Base(path), "handler_") {
			for _, m := range decoded.FindAllSubmatch(src, -1) {
				used[string(m[1])] = path
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(used) == 0 {
		t.Fatal("no handler DTOs found; is the walk root right?")
	}
	var missing []string
	for dto, path := range used {
		if !has[dto] {
			missing = append(missing, dto+" ("+path+")")
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("decoded by a handler but has no Validate(): %s", m)
	}
}
