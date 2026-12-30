// Copyright (c) 2026 Aristarh Ucolov.
//go:build windows

package util

import (
	"errors"
	"syscall"
)

const (
	errSharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	errLockViolation    = syscall.Errno(33) // ERROR_LOCK_VIOLATION
)

// inUse reports a file another program has open.
func inUse(err error) bool {
	return errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation)
}

// denied reports "Access is denied": Windows' answer for replacing a file that
// is open as well as for one without the rights.
func denied(err error) bool { return errors.Is(err, syscall.ERROR_ACCESS_DENIED) }
