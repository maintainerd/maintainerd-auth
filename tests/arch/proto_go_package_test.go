package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// publishedGoPackage is the import path of the generated stubs in the nested
// module github.com/maintainerd/maintainerd-auth/api (ECO-040).
const publishedGoPackage = "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1;authv1"

var goPackageOption = regexp.MustCompile(`(?m)^option go_package = "([^"]*)";`)

// ECO-040: proto/buf.yaml lets go_package change (FILE_SAME_GO_PACKAGE is
// excepted from buf breaking), so this test pins it: every proto must generate
// into the published, importable module, never back under internal/.
func TestProtoGoPackageIsPublished(t *testing.T) {
	root := repoRoot(t)
	protos, err := filepath.Glob(filepath.Join(root, "proto", "maintainerd", "auth", "v1", "*.proto"))
	if err != nil {
		t.Fatal(err)
	}
	if len(protos) == 0 {
		t.Fatal("no protos found under proto/maintainerd/auth/v1")
	}
	for _, p := range protos {
		body, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m := goPackageOption.FindAllSubmatch(body, -1)
		if len(m) != 1 || string(m[0][1]) != publishedGoPackage {
			t.Errorf("%s: go_package must be exactly %q", filepath.Base(p), publishedGoPackage)
		}
	}
}
