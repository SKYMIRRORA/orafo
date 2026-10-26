package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
)

func registerConsoleObservationsOpenAPI(paths, schemas domain.Row) {
	paths["/developer/console/observations"] = domain.Row{"get": domain.Row{
		"summary":     "Read bounded original Run queue, attempt ledger and worker observations",
		"description": "Current allowlisted developer browser session only; bearer and ordinary owner/editor do not grant access. Current actor and workspace membership are rechecked. A three-second Store deadline bounds lock waits and all observation queries; source failure returns 503, never an empty success. At most 100 own Runs and 1000 original attempts; no request/render/content/provider ticket or credentials. Queue wait is the first running state event, never provider latency; missing events remain unknown. Credits are exact integer strings from original billing holds, not final supplier invoices. Worker freshness is compared with serverObservedAt and the declared stale threshold; stale is not death. At most 10 original asset verification receipts match the current authority/data epoch and workspace; they cover only provided-index local bytes, not all assets, database backup completeness or restorability. Paths, names, object keys and credentials are absent. Pending requires an explicit operator resume of the original receipt; this GET never resumes it. Full backupStatus remains uncollected. This GET does not reserve, settle, retry, dispatch, verify, back up or restore anything.",
		"security":    []domain.Row{{"sessionCookie": []string{}}},
		"responses":   domain.Row{"200": domain.Row{"description": "Current bounded observations", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, data.ConsoleObservations{})}}}, "403": domain.Row{"description": "Current developer browser authority required"}, "503": domain.Row{"description": "Observation source unavailable; no stale success response is substituted"}},
	}}
}
