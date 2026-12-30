//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"syscall"
)

// sameDisk reports whether two folders are on the same disk or volume.
func sameDisk(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	if err != nil {
		return false
	}
	x, ok := first.Sys().(*syscall.Stat_t)
	y, also := second.Sys().(*syscall.Stat_t)
	return ok && also && x.Dev == y.Dev
}

func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
