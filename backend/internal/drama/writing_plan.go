package drama

import "github.com/santhosh-tekuri/jsonschema/v6"

const WritingPlanReadOperation = "drama.writing_plan.read"

// An optional bounded capability. It is not appended to old native task
// definitions, so old definitions and approved Runs keep their original tools.
func registerWritingPlanOperation(compiler *jsonschema.Compiler, ops *[]OperationDefinition) error {
	text := map[string]any{"type": "string", "minLength": 1, "maxLength": 128}
	digest := map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	op := OperationDefinition{OperationID: WritingPlanReadOperation, Available: true, AllowedRoles: []string{"episode_writer"}, SideEffect: "read", Idempotency: "original callId and frozen writing plan digest; complete read receipt; never adoption"}
	op.InputSchema = closedObject(map[string]any{"inputRefId": map[string]any{"enum": []string{"writing-plan", "writing-plan-review"}}}, []string{"inputRefId"})
	op.OutputSchema = closedObject(map[string]any{"inputRefId": text, "sourceDigest": digest, "data": true, "coverage": closedObject(map[string]any{"readReceiptId": text, "complete": map[string]any{"const": true}}, []string{"readReceiptId", "complete"})}, []string{"inputRefId", "sourceDigest", "data", "coverage"})
	return registerProfessionalOperation(compiler, op, ops)
}
