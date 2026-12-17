//go:build linux || darwin

package main

import "syscall"

func installerProcessAttrs() *syscall.SysProcAttr {
	// Keep vendor scripts such as Copilot from reading the controlling terminal.
	return &syscall.SysProcAttr{Setsid: true}
}
