import type { ReferenceBindingRow } from "./workspace-anchors";

export type Session = {
  role: string;
  developer?: boolean;
  user: { id: string; name: string; role: string };
  workspace: { id: string; name: string; role: string };
  csrfToken: string;
};

export type ApiErrorBody = {
  code: string;
  message: string;
  retryable?: boolean;
  details?: unknown;
  currentRevision?: number;
  requestId?: string;
};

export type ProjectRow = {
  id: string;
  branchId: string;
  boardId: string;
  timelineId: string;
  name: string;
  kind: string;
  description: string;
  status: string;
  tags: string[] | null;
  revision: number;
  createdAt: string;
  updatedAt: string;
};

export type BriefRow = { id: string; revision: number; goal?: string; style?: string; aspectRatio?: string; durationSeconds?: number };
export type EntityRow = { id: string; type: string; title: string; content?: unknown; properties?: Record<string, unknown> | null; revision: number; createdAt?: string };
export type BoardItemRow = { id: string; entityId: string; x: number; y: number; width?: number; height?: number; revision: number };
export type RelationRow = { id: string; sourceId: string; targetId: string; type: string; revision: number };
export type TakeRow = { id: string; entityId: string; assetId: string; selected: boolean; revision: number; status?: string; label?: string; provenance?: Record<string, unknown> | null; createdAt: string };
export type AssetRow = { id: string; projectId?: string; workspaceId?: string; mimeType?: string; name?: string; sha256?: string; width?: number; height?: number; durationMs?: number };
export type CaptionRow = { id: string; revision: number; startTick: number; endTick: number; text: string; timebase?: number };
export type ClipRow = {
  id: string;
  entityId?: string | null;
  kind?: string;
  revision: number;
  takeId?: string | null;
  trackId?: string;
  startTick?: number;
  durationTick?: number;
  timebase?: number;
  sourceTimebase?: number;
  sourceInTick?: number;
  volume?: number;
  audioFades?: { fadeInTick?: number; fadeOutTick?: number } | null;
  playbackRate?: { numerator?: number; denominator?: number };
  visual?: { version?: number; scaleBP?: number; opacityBP?: number; position?: { xBP?: number; yBP?: number }; crop?: { leftBP?: number; topBP?: number; rightBP?: number; bottomBP?: number } };
  pictureMotion?: { version?: number; timebase?: number; interpolation?: string; basisDurationTick?: number; offsetTick?: number; end?: { scaleBP?: number; position?: { xBP?: number; yBP?: number } } };
};
export type TrackRow = { id: string; kind?: string; name?: string; order?: number; sortOrder?: number; revision?: number; locked?: boolean; muted?: boolean };
export type EntityRefRow = { id: string; entityId?: string | null };

export type Snapshot = {
	/** Read-only server origin projections; imported metadata grants no access. */
	novelEpisodeLinks?: Record<string, unknown>[];
	propAssetReferences?: Record<string, unknown>[];
  project: ProjectRow;
  brief: BriefRow;
  entities: EntityRow[];
  boardItems: BoardItemRow[];
  relations: RelationRow[];
  referenceBindings?: ReferenceBindingRow[];
  takes: TakeRow[];
  assets: AssetRow[];
  tracks?: TrackRow[];
  clips?: ClipRow[];
  captions?: CaptionRow[];
  scripts?: EntityRefRow[];
  speechDocuments?: EntityRefRow[];
  constraints?: EntityRefRow[];
  comments?: EntityRefRow[];
};

export type CommandResult = {
  commandId: string;
  projectRevision: number;
  revisions: Record<string, number>;
  replayed?: boolean;
};
