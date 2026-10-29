import {z} from 'zod';

const uuid=z.string().uuid(),hash=z.string().regex(/^[a-f0-9]{64}$/),rev=z.number().int().positive().safe(),tick=z.number().int().nonnegative().safe();
// This module has no runtime import from the ordinary review client, allowing
// its optional field to share one strict shape without a circular initializer.
const pin=z.object({projectId:uuid,branchId:uuid,entityId:uuid,entityRevision:rev,usageId:uuid,usageRevision:rev,timelineId:uuid,trackId:uuid,trackKind:z.enum(['video','audio']),oldTakeId:uuid,startTick:tick,sourceInTick:tick,durationTick:rev,playbackRate:z.object({numerator:rev.max(1000000),denominator:rev.max(1000000)}).strict(),takeId:uuid,takeRevision:rev,assetId:uuid,sha256:hash,size:rev.max(128*1024*1024),mimeType:z.string(),durationMs:tick,provenanceSha256:hash}).strict();
export const mediaRecheckWindowSchema=z.object({kind:z.enum(['still','range']),startTick:tick,endTick:tick,timebase:z.literal(1000)}).strict();
export const mediaRecheckPlaybackSchema=z.object({loaded:z.boolean(),ended:z.boolean(),coverage:z.array(z.object({startTick:tick,endTick:rev}).strict()).max(64)}).strict();
export const mediaRecheckObservationSchema=z.object({state:z.enum(['observed','inferred','uncertain','not_reviewed']),text:z.string().max(2000)}).strict();
export const mediaRecheckEvidenceSchema=z.object({playback:mediaRecheckPlaybackSchema,picture:mediaRecheckObservationSchema,sound:mediaRecheckObservationSchema}).strict();
export const mediaRecheckRefSchema=z.object({id:uuid,revision:rev,digest:hash}).strict();
export const mediaRecheckOriginalSchema=z.object({source:pin,window:mediaRecheckWindowSchema,issues:z.array(z.object({issueId:z.string().regex(/^mi-[a-f0-9]{64}$/),index:tick.max(11),text:z.string().min(1).max(500)}).strict()).min(1).max(12)}).strict();
export const mediaCandidateRecheckSchema=z.object({originalReview:mediaRecheckRefSchema,originalSnapshot:mediaRecheckOriginalSchema,originalObservation:mediaRecheckEvidenceSchema,mapping:z.object({originalWindow:mediaRecheckWindowSchema,candidateWindow:mediaRecheckWindowSchema,evidence:z.string().max(1000)}).strict(),resolutions:z.array(z.object({issueId:z.string().regex(/^mi-[a-f0-9]{64}$/),state:z.enum(['supported','needs_revision','unverified']),evidence:z.string().max(2000)}).strict()).min(1).max(12)}).strict();
export const mediaCandidateRecheckAssessmentSchema=z.object({status:z.enum(['needs_revision','unverified','source_changed','self_checked','independently_supported']),independent:z.boolean(),originalCurrent:z.boolean(),candidateCurrent:z.boolean(),blockingCodes:z.array(z.string())}).strict();
export const mediaCandidateRecheckSourceSchema=z.object({original:mediaRecheckRefSchema,originalReviewerId:uuid,originalSnapshot:mediaRecheckOriginalSchema,candidatePin:pin,candidateDigest:hash,independent:z.boolean()}).strict();
export type MediaCandidateRecheck=z.infer<typeof mediaCandidateRecheckSchema>;
export type MediaRecheckObservation=z.infer<typeof mediaRecheckEvidenceSchema>;
export type MediaRecheckSource=z.infer<typeof mediaCandidateRecheckSourceSchema>;
export type MediaRecheckRef=z.infer<typeof mediaRecheckRefSchema>;
