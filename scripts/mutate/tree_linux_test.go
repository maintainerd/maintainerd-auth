//go:build linux

package main

import (
	"os/exec"
	"testing"
	"time"
)

// treeRSS sees a running child of the group and stopTree ends it.
func TestTreeRSSAndStopTree(t *testing.T) {
	cmd := exec.Command("sleep", "30") // #nosec G204 -- fixed test command
	own(cmd)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	// Right after Start the child may not have exec'd yet, so its RSS can read 0.
	deadline := time.Now().Add(2 * time.Second)
	for treeRSS(cmd) <= 0 {
		if time.Now().After(deadline) {
			t.Fatal("treeRSS of a running child = 0")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopTree(cmd)
	if err := cmd.Wait(); err == nil {
		t.Fatal("the child survived stopTree")
	}
}
