//go:build !darwin

package main

import "errors"

const residentFlag = "--resident"

func runResident() error { return errors.New("the resident app is macOS only") }

func openWindow(string) error {
	return errors.New("native windows are macOS only; use --no-window")
}

func runDebugSnapshot(string, string, string) error {
	return errors.New("--debug-snapshot is macOS only")
}
