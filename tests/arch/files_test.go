package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// R5 / ARC-019: a domain file is named after its role (model_, service_,
// handler_, validation_, repository_, routes.go, types.go, deps.go,
// foundation.go) or after the one thing it does (relay.go, deliver.go). A
// role with no subject, or a grab-bag name, says nothing about what is inside.
func TestDomainFilesHaveHonestNames(t *testing.T) {
	banned := map[string]bool{
		"handler.go": true, "service.go": true, "repository.go": true, "model.go": true,
		"helpers.go": true, "helper.go": true, "utils.go": true, "util.go": true,
		"common.go": true, "misc.go": true,
	}
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) != "" && banned[filepath.Base(f.path)] {
			got[f.path] = true
		}
	}
	ratchet(t, "R5 honest file names", got, nil)
}

// R24 / ARC-019: shared test support lives in the four names
// code-structure.md lists, so a reader finds every mock and helper of a
// package in the same place.
func TestTestHelperFilesUseTheSharedNames(t *testing.T) {
	allowed := map[string]bool{
		"mock_test.go": true, "mock_repos_test.go": true,
		"http_testhelpers_test.go": true, "testhelpers_test.go": true,
	}
	root := repoRoot(t)
	got := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		if !strings.HasSuffix(name, "_test.go") || allowed[name] {
			return nil
		}
		stem := strings.TrimSuffix(name, "_test.go")
		if _, err := os.Stat(filepath.Join(filepath.Dir(p), stem+".go")); err == nil {
			return nil // mirrors a source file, e.g. token_helper_test.go
		}
		if strings.Contains(stem, "helper") || strings.Contains(stem, "test_setup") || strings.HasPrefix(stem, "mock") || strings.HasSuffix(stem, "_mock") {
			rel, _ := filepath.Rel(root, p)
			got[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ratchet(t, "R24 shared test helper names", got, testHelperNameAllowList)
}
