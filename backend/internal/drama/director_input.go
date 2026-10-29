package drama

import "github.com/santhosh-tekuri/jsonschema/v6"

const DirectorInputReadOperation = "drama.director.input.read"

// Optional read for shot.revise when a prior shot candidate is frozen.
// Not appended to shot.plan or candidate-free revise, so those Runs keep
// their original tool lists.
func registerDirectorInputReadOperation(compiler *jsonschema.Compiler, ops *[]OperationDefinition) error {
	text := map[string]any{"type": "string", "minLength": 1, "maxLength": 128}
	digest := map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	op := OperationDefinition{OperationID: DirectorInputReadOperation, Available: true, AllowedRoles: []string{"director"}, SideEffect: "read", Idempotency: "original callId and frozen candidate digest; complete read receipt; never adoption"}
	op.InputSchema = closedObject(map[string]any{"inputRefId": map[string]any{"enum": []string{"candidate-source"}}}, []string{"inputRefId"})
	op.OutputSchema = closedObject(map[string]any{"inputRefId": text, "sourceDigest": digest, "data": true, "coverage": closedObject(map[string]any{"readReceiptId": text, "complete": map[string]any{"const": true}}, []string{"readReceiptId", "complete"})}, []string{"inputRefId", "sourceDigest", "data", "coverage"})
	return registerProfessionalOperation(compiler, op, ops)
}
