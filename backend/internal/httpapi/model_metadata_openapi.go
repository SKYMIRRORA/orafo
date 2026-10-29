package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func registerModelMetadataOpenAPI(paths, schemas domain.Row) {
	paths["/developer/models/channels/{channelID}/transport-check"] = domain.Row{"get": domain.Row{"summary": "Check configured channel TCP/TLS reachability without HTTP or credentials", "security": []domain.Row{{"sessionCookie": []string{}}}, "description": "Developer browser session required. No provider request, authentication check, generation or billing. Network reachability does not prove model readiness.", "parameters": []domain.Row{{"name": "channelID", "in": "path", "required": true, "schema": domain.Row{"type": "string", "enum": []string{"text", "image", "video", "tts", "asr", "audio-minimax", "qwen-image", "decision"}}}}, "responses": domain.Row{"200": domain.Row{"description": "Transport-only result", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, gateway.ChannelTransportCheck{})}}}, "400": domain.Row{"description": "Unknown channel or unsupported query"}, "403": domain.Row{"description": "Developer authority required"}}}}
	paths["/developer/models"] = domain.Row{
		"get":  domain.Row{"summary": "Read model metadata and missing upstream names (explicit developer session only)", "responses": domain.Row{"200": domain.Row{"description": "Current persisted model metadata", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, ModelManagementView{})}}}}},
		"post": domain.Row{"summary": "Save model metadata with original command ID and revision CAS (explicit developer session only)", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, data.SaveModelMetadataInput{})}}}, "responses": domain.Row{"200": domain.Row{"description": "Original saved metadata receipt", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, gateway.ModelMetadata{})}}}}},
	}
	paths["/developer/models/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read the original actor's model metadata command receipt", "parameters": []domain.Row{{"name": "commandID", "in": "path", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original command receipt", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, gateway.ModelMetadata{})}}}}}}
	for _, path := range []string{"/developer/models", "/developer/models/commands/{commandID}"} {
		for _, operation := range paths[path].(domain.Row) {
			op := operation.(domain.Row)
			op["security"] = []domain.Row{{"sessionCookie": []string{}}}
			op["description"] = "Current server-allowlisted developer browser session and active workspace membership are required. Owner, subscription and bearer scopes do not grant developer access. Cookie writes require CSRF. Metadata is global to this deployment; enablement does not grant provider configuration, pricing or commercial readiness. Status applies only to new provider sending. Original attempts, unknown outcomes, confirmed quotes and settlements keep their identities. Save uses original command receipts and row revision CAS; it never changes routes, credentials or price lists."
			responses := op["responses"].(domain.Row)
			responses["403"] = domain.Row{"description": "Current developer browser authority is required"}
			responses["503"] = domain.Row{"description": "Persisted metadata is unavailable; no new provider sending is admitted"}
		}
	}
	paths["/developer/models"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)["409"] = domain.Row{"description": "Stale revision or original command identity conflict; preserve the original request"}

	paths["/developer/models/channel-keys"] = domain.Row{
		"get": domain.Row{"summary": "List masked channel API key slots (explicit developer session only)", "responses": domain.Row{"200": domain.Row{"description": "Masked channel key slots; raw secrets never appear", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, channelKeysView{})}}}}},
		"put": domain.Row{"summary": "Update channel API keys in backend/.env.local and process env (explicit developer session only)", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, channelKeysPutBody{})}}}, "responses": domain.Row{"200": domain.Row{"description": "Updated masked slots", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, channelKeysView{})}}}}},
	}
	for _, path := range []string{"/developer/models/channel-keys"} {
		for _, operation := range paths[path].(domain.Row) {
			op := operation.(domain.Row)
			op["security"] = []domain.Row{{"sessionCookie": []string{}}}
			op["description"] = "Current server-allowlisted developer browser session required. Keys remain in backend/.env.local and process environment. Responses expose masks only. The dedicated channel transport-check route performs TCP/TLS only, never provider authentication or generation."
			responses := op["responses"].(domain.Row)
			responses["403"] = domain.Row{"description": "Current developer browser authority is required"}
			responses["400"] = domain.Row{"description": "Unknown slot, wrong key prefix, or env file conflict"}
		}
	}
}
