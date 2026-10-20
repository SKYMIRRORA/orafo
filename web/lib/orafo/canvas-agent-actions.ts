import { z } from "zod";

const uuid = z.string().uuid();
const hash = z.string().regex(/^[a-f0-9]{64}$/i);
const integer = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER);
const prose = (max: number) => z.string().max(max).refine(value => value.trim().length > 0);

const quoteSchema = z.object({
  version: prose(120), credits: integer.min(1), estimate: z.literal(false),
  lines: z.array(z.object({ sku: prose(120), model: prose(200), calls: z.literal(1), perCall: integer.min(1), credits: integer.min(1) }).strict()).length(1),
}).strict();

const imageRequestSchema = z.object({
  id: uuid, sessionId: uuid, projectId: uuid, branchId: uuid, targetObjectId: uuid,
  goal: prose(24_000), modality: z.literal("image"), mode: z.literal("delegate"),
  budget: z.object({ maxSteps: z.literal(1), maxImages: z.literal(1), maxAudio: z.literal(0), maxVideos: z.literal(0), maxOutputTokens: z.literal(4000), maxDurationSeconds: z.literal(900) }).strict(),
  size: z.string().regex(/^[1-9]\d*x[1-9]\d*$/),
  imageCapabilityId: z.literal("image.generate").optional(),
  imageProvider: z.enum(["qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1"]).optional(),
}).strict().refine(request => Boolean(request.imageCapabilityId) !== Boolean(request.imageProvider));

const common = {
  schemaVersion: z.literal(1), id: uuid, parentRunId: uuid, toolCallId: prose(200),
  projectId: uuid, branchId: uuid, targetObjectId: uuid, targetRevision: integer.min(1),
  requiresConfirmation: z.literal(true), written: z.literal(false), generationStarted: z.literal(false), referencesConsumed: z.literal(false),
  prompt: prose(24_000),
};

const actionSchema = z.discriminatedUnion("kind", [
  z.object({ ...common, kind: z.literal("object_text"), state: z.literal("awaiting_review"), title: prose(120) }).strict(),
  z.object({
    ...common, kind: z.literal("image_generation"), state: z.literal("awaiting_confirmation"),
    model: prose(200), size: z.string().regex(/^[1-9]\d*x[1-9]\d*$/), briefRevision: integer.min(1),
    quote: quoteSchema, quoteToken: hash, childRunId: uuid, modelConfigurationId: hash, request: imageRequestSchema,
  }).strict(),
]).superRefine((action, context) => {
  if (action.kind !== "image_generation") return;
  const request = action.request, line = action.quote.lines[0];
  if (request.id !== action.childRunId || request.sessionId !== action.childRunId || request.projectId !== action.projectId || request.branchId !== action.branchId || request.targetObjectId !== action.targetObjectId || request.goal !== action.prompt || request.size !== action.size) {
    context.addIssue({ code: z.ZodIssueCode.custom, message: "The frozen image request does not match its proposal." });
  }
  if (line.model !== action.model || line.credits !== action.quote.credits || line.perCall !== action.quote.credits || request.imageProvider !== undefined && request.imageProvider !== action.model) {
    context.addIssue({ code: z.ZodIssueCode.custom, message: "The image model or single-image quote is inconsistent." });
  }
});

export type CanvasAgentAction = z.infer<typeof actionSchema>;
export type CanvasObjectTextAction = Extract<CanvasAgentAction, { kind: "object_text" }>;
export type CanvasImageGenerationAction = Extract<CanvasAgentAction, { kind: "image_generation" }>;

const actionListSchema = z.array(actionSchema).max(48).refine(actions => new Set(actions.map(action => action.id)).size === actions.length);
const agentRunSchema = z.object({
  id: uuid, modality: z.literal("text"),
  canvasAgent: z.object({ schemaVersion: z.literal(2) }).passthrough(),
  scope: z.object({ projectId: uuid, branchId: uuid, objectIds: z.array(uuid).length(1) }).passthrough(),
}).passthrough();

/** Only returns actions bound to this exact original agent run and target.
 * The workbench separately compares this run with the currently open branch. */
export function canvasAgentActionsFromRun(run: unknown): CanvasAgentAction[] {
  const parent = agentRunSchema.safeParse(run);
  if (!parent.success) return [];
  const parsed = actionListSchema.safeParse(parent.data.canvasActions);
  if (!parsed.success) return [];
  const { id, scope } = parent.data;
  if (parsed.data.some(action => action.parentRunId !== id || action.projectId !== scope.projectId || action.branchId !== scope.branchId || action.targetObjectId !== scope.objectIds[0])) return [];
  return parsed.data;
}

const observationSchema = z.object({
  schemaVersion: z.literal(1), kind: z.enum(["image_pixels", "saved_metadata"]), assetId: uuid, sha256: hash,
  mimeType: prose(120), width: integer, height: integer, durationMs: integer,
  inputStatus: z.enum(["prepared", "sent_to_model", "metadata_only"]), detail: z.enum(["low", "none"]),
  coverage: prose(2000), limitations: z.array(prose(500)).max(16),
}).strict().superRefine((observation, context) => {
  const pixels = observation.kind === "image_pixels";
  if (pixels && (observation.inputStatus === "metadata_only" || observation.detail !== "low" || !observation.mimeType.startsWith("image/") || observation.width < 1 || observation.height < 1) || !pixels && (observation.inputStatus !== "metadata_only" || observation.detail !== "none")) {
    context.addIssue({ code: z.ZodIssueCode.custom, message: "The observed media coverage and input status are inconsistent." });
  }
});
const observationsSchema = z.array(observationSchema).max(11).refine(observations => observations.filter(item => item.kind === "image_pixels").length <= 3 && observations.filter(item => item.kind === "saved_metadata").length <= 8);
export type CanvasMediaObservation = z.infer<typeof observationSchema>;

/** These are actual byte-preparation and request observations, not a model's
 * description of a scene or proof that an entire video or audio was reviewed. */
export function canvasMediaObservationsFromRun(run: unknown): CanvasMediaObservation[] {
  const parent = agentRunSchema.safeParse(run);
  if (!parent.success) return [];
  const parsed = observationsSchema.safeParse(parent.data.canvasMediaObservations);
  return parsed.success ? parsed.data : [];
}
