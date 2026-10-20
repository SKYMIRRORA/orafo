package workflows

import (
	"testing"
	"time"
)

func TestControlActivitiesBoundDBExecutionWithoutExpiringInWorkerQueue(t *testing.T) {
	options := controlActivityOptions()
	if options.ScheduleToStartTimeout != 0 || options.ScheduleToCloseTimeout != 0 {
		t.Fatal("queued control activities must not expire behind long provider calls")
	}
	if options.StartToCloseTimeout != 30*time.Second || options.RetryPolicy == nil || options.RetryPolicy.MaximumAttempts != 5 {
		t.Fatal("DB execution and retry bounds were weakened", options)
	}
}
