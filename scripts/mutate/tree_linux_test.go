//go:build linux

package main

import (
	"os/exec"
	"testing"
)

// treeRSS sees a running child of the group and stopTree ends it.
func TestTreeRSSAndStopTree(t *testing.T) {
	cmd := exec.Command("sleep", "30") // #nosec G204 -- fixed test command
	own(cmd)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	if treeRSS(cmd) <= 0 {
		t.Fatal("treeRSS of a running child = 0")
	}
	stopTree(cmd)
	if err := cmd.Wait(); err == nil {
		t.Fatal("the child survived stopTree")
	}
}
