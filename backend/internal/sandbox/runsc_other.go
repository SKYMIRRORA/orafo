//go:build !linux

package sandbox

import "context"

type RunscDriver struct{}

func NewRunscDriver(DriverConfig) (*RunscDriver, error) { return nil, failure("sandbox_unavailable") }
func (*RunscDriver) ProfileDigest() string              { return "" }
func (*RunscDriver) Execute(context.Context, Request) (Operation, error) {
	return Operation{}, failure("sandbox_unavailable")
}
func (*RunscDriver) Stop(context.Context, string) error  { return failure("sandbox_unavailable") }
func RunWatchdog(DriverConfig, string, int64, int) error { return failure("sandbox_unavailable") }
