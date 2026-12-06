package arch

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// deadcodeLine matches "internal/x/y.go:12:6: unreachable func: T.Name".
var deadcodeLine = regexp.MustCompile(`^([^:]+):\d+:\d+: unreachable func: (\S+)$`)

// R22 / ARC-018: nothing is unreachable from cmd/server. Runs the deadcode
// tool (golang.org/x/tools/cmd/deadcode); the findings of today are listed and
// may only shrink. Without the tool on PATH the test skips, unless
// ARCH_REQUIRE_DEADCODE=1, which CI sets so the check cannot skip there.
func TestNothingUnreachableFromTheServer(t *testing.T) {
	bin, err := exec.LookPath("deadcode")
	if err != nil {
		if os.Getenv("ARCH_REQUIRE_DEADCODE") == "1" {
			t.Fatal("deadcode is not on PATH; go install golang.org/x/tools/cmd/deadcode")
		}
		t.Skip("deadcode is not on PATH")
	}
	cmd := exec.Command(bin, "./cmd/server")
	cmd.Dir = repoRoot(t)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("deadcode: %v\n%s", err, out)
	}
	got := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		m := deadcodeLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("unexpected deadcode output %q", line)
		}
		got[m[1]+": "+m[2]] = true
	}
	ratchet(t, "R22 unreachable from cmd/server", got, deadcodeAllowList)
}
