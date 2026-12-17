//go:build !linux && !darwin

package main

import "syscall"

func installerProcessAttrs() *syscall.SysProcAttr { return nil }
