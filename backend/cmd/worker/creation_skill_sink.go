package main

import (
	"context"
	"errors"
	"strings"

	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Keep the standalone skill worker's output boundary when the full worker
// consumes its queue. All ordinary Runs retain their existing sink behavior.
func guardCreationSkillSink(next harness.ArtifactSink) harness.ArtifactSink {
	return func(ctx context.Context, run harness.Run, operation string, file gateway.Artifact) (string, error) {
		if strings.HasPrefix(run.Goal, "[[creation-skill:") {
			if err := harness.ValidateCreationSkillRun(run); err != nil {
				return "", err
			}
			if operation != run.ID+"-step-0001-output-0" || file.MIME != "text/markdown" {
				return "", errors.New("creation skill output must be the original single text candidate")
			}
		}
		return next(ctx, run, operation, file)
	}
}
