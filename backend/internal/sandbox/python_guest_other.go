//go:build !linux

package sandbox

func RunGuestPython() error { return failure("sandbox_unavailable") }
