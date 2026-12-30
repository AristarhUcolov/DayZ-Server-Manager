// Copyright (c) 2026 Aristarh Ucolov.
//go:build !windows

package util

// Elsewhere a file that is open can be replaced and read at any time.
func inUse(error) bool  { return false }
func denied(error) bool { return false }
