//go:build !unix

package main

// spawnDetached: the hook does not run off macOS and Linux (REQ-PL-3).
func spawnDetached(string, ...string) {}

// osUsage: no resource reading off macOS and Linux.
func osUsage() Usage { return Usage{} }
