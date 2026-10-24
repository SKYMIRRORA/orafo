package harness

import "orafo/internal/gateway"

// A late response may settle the original operation and its actual usage, but
// forgetting its input also forbids restoring any returned prose or messages.
// These are typed receipt fields only; this helper never authorizes a lookup,
// download, retry or new provider request.
func forgottenProviderMetadata(result gateway.Result, problem *gateway.Error) (gateway.Result, *gateway.Error) {
	out := gateway.Result{
		ProviderRequestID: result.ProviderRequestID,
		FinishReason:      result.FinishReason,
		InputTokens:       result.InputTokens,
		OutputTokens:      result.OutputTokens,
		ArtifactRefs:      append([]string(nil), result.ArtifactRefs...),
		Outcome:           result.Outcome,
		UsageCertainty:    result.UsageCertainty,
	}
	if result.Execution != nil {
		execution := *result.Execution
		out.Execution = &execution
	}
	if result.ProviderJob != nil {
		job := *result.ProviderJob
		job.DownloadURL = ""
		out.ProviderJob = &job
	}
	var failure *gateway.Error
	if problem != nil {
		failure = &gateway.Error{Code: problem.Code, Certainty: problem.Certainty, Retryable: problem.Retryable}
	}
	return out, failure
}
