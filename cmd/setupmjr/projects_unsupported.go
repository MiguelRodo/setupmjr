//go:build !linux && !darwin

package main

import "errors"

func projectsSchedule(string, string, bool) error {
	return errors.New("use WSL, Linux or macOS for scheduling")
}
func projectsScheduled(string, string, bool) error { return errors.New("unsupported scheduler") }
