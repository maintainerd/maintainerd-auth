//go:build linux

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func own(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// stopTree kills the whole process group `own` made.
func stopTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// treeRSS is the resident bytes of every process in cmd's group, from /proc.
func treeRSS(cmd *exec.Cmd) int64 {
	if cmd.Process == nil {
		return 0
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat") // #nosec G304 -- /proc entry named by the kernel
		if err != nil {
			continue
		}
		// pid (comm) state ppid pgrp ... rss is field 24; comm may hold spaces.
		rest := string(b[strings.LastIndexByte(string(b), ')')+1:])
		f := strings.Fields(rest)
		if len(f) < 22 {
			continue
		}
		if pgrp, _ := strconv.Atoi(f[2]); pgrp != cmd.Process.Pid {
			continue
		}
		pages, _ := strconv.ParseInt(f[21], 10, 64)
		total += pages * int64(os.Getpagesize())
	}
	return total
}
