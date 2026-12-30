//go:build !linux && !darwin && !windows

package main

func sameDisk(string, string) bool { return false }

func diskFull(error) bool { return false }
