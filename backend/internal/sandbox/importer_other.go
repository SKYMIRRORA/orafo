//go:build !linux

package sandbox

func readRegular(string, int) ([]byte, error) { return nil, failure("sandbox_unavailable") }
