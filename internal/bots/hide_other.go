//go:build !windows

package bots

import "os/exec"

func hideWindow(*exec.Cmd) {}
