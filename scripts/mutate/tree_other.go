//go:build !linux

package main

import "os/exec"

// Without /proc there is no memory guard; the -timeout and the backstop remain.
func own(*exec.Cmd)           {}
func treeRSS(*exec.Cmd) int64 { return 0 }
func stopTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
