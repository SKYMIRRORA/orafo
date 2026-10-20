//go:build !linux

package sandbox

import "os"

func lockJournal(string) (*os.File, error) { return nil, failure("sandbox_unavailable") }
func unlockJournal(f *os.File) error       { return f.Close() }
func syncDirectory(string) error           { return failure("sandbox_unavailable") }
