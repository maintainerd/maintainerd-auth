package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// lintAllowListSize is the number of allow-list entries (ARC-016 and TST-024
// case 8) in .golangci.yml today. Lower it when an entry is deleted; never raise it.
const lintAllowListSize = 657

var (
	ticketID   = regexp.MustCompile(`\b(ARC|DAT|TST)-\d{3}\b`)
	singleFile = regexp.MustCompile(`^\^[^*?|\[\]()]+\\\.go\$$`)
)

// ARC-016: the golangci-lint architecture rules carry today's findings as
// exclusion rules in .golangci.yml. Each entry names the ticket that removes it,
// covers one linter in one file and pins the finding by its text, so a new
// finding still fails lint. The list may only shrink: this test fixes its size,
// and CI fails on an entry that no longer matches (warn-unused).
// A rule with a comment above it and none after it is a documented, permanent
// scoping rule, not an allow-list entry.
func TestLintAllowListOnlyShrinks(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	rules := lookup(&doc, "linters", "exclusions", "rules")
	if rules == nil || rules.Kind != yaml.SequenceNode {
		t.Fatal(".golangci.yml has no linters.exclusions.rules")
	}
	entries := 0
	for _, rule := range rules.Content {
		if rule.LineComment == "" && rule.HeadComment != "" {
			continue // a documented scoping rule
		}
		entries++
		line := rule.Line
		if !ticketID.MatchString(rule.LineComment) {
			t.Errorf(".golangci.yml:%d: allow-list entry names no ticket (`# ARC-0nn`)", line)
		}
		if l := lookup(rule, "linters"); l == nil || len(l.Content) != 1 {
			t.Errorf(".golangci.yml:%d: an allow-list entry covers exactly one linter", line)
		}
		if p := lookup(rule, "path"); p == nil || !singleFile.MatchString(p.Value) {
			t.Errorf(".golangci.yml:%d: an allow-list entry covers one file (path '^dir/file\\.go$')", line)
		}
		if lookup(rule, "text") == nil {
			t.Errorf(".golangci.yml:%d: an allow-list entry pins its finding with text", line)
		}
		for _, k := range []string{"path-except", "source-except"} {
			if lookup(rule, k) != nil {
				t.Errorf(".golangci.yml:%d: an allow-list entry may not use %s", line, k)
			}
		}
	}
	switch {
	case entries > lintAllowListSize:
		t.Errorf(".golangci.yml has %d allow-list entries, more than %d: fix the new finding instead", entries, lintAllowListSize)
	case entries < lintAllowListSize:
		t.Errorf(".golangci.yml has %d allow-list entries; lower lintAllowListSize to %d", entries, entries)
	}
}

// lookup walks mapping keys from n (a document or mapping node).
func lookup(n *yaml.Node, keys ...string) *yaml.Node {
	if n.Kind == yaml.DocumentNode && len(n.Content) == 1 {
		n = n.Content[0]
	}
	for _, k := range keys {
		if n.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == k {
				next = n.Content[i+1]
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}
