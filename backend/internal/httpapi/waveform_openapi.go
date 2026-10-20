package httpapi

import "orafo/internal/domain"

func registerWaveformOpenAPI(paths, schemas domain.Row) {
	boundedInt := func(lo, hi int64) domain.Row { return domain.Row{"type": "integer", "minimum": lo, "maximum": hi} }
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	index := boundedInt(0, 63)
	sample := boundedInt(0, domain.WaveformMaxSamples)
	schemas["WaveformSource"] = obj(domain.Row{"assetId": UUIDSchema(), "sha256": sha, "size": boundedInt(1, domain.WaveformMaxBytes)}, "assetId", "sha256", "size")
	schemas["WaveformAlgorithm"] = obj(domain.Row{"id": domain.Row{"type": "string", "const": domain.WaveformAlgorithm}, "sampleRate": domain.Row{"type": "integer", "const": 48000}, "baseSamplesPerBin": domain.Row{"type": "integer", "const": 256}, "ffmpegBuildDigest": sha, "ffprobeBuildDigest": sha}, "id", "sampleRate", "baseSamplesPerBin", "ffmpegBuildDigest", "ffprobeBuildDigest")
	schemas["WaveformAudioStream"] = obj(domain.Row{"streamIndex": index, "channels": boundedInt(1, 64), "sampleRate": boundedInt(1, 384000)}, "streamIndex", "channels", "sampleRate")
	schemas["WaveformLevel"] = obj(domain.Row{"level": boundedInt(0, 10), "samplesPerBin": boundedInt(256, 262144), "binCount": boundedInt(1, 337500)}, "level", "samplesPerBin", "binCount")
	peaks := domain.Row{"type": "array", "items": numberSchema(), "maxItems": 4096, "description": "Finite raw float PCM extrema, possibly outside [-1,1]; exact zero is preserved. Not loudness, post-volume or mixed program audio."}
	schemas["WaveformChannel"] = obj(domain.Row{"index": boundedInt(0, 1), "min": peaks, "max": peaks}, "index", "min", "max")
	schemas["AssetWaveform"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "kind": domain.Row{"type": "string", "const": "asset-waveform"}, "scope": obj(domain.Row{"workspaceId": UUIDSchema(), "actorId": UUIDSchema()}, "workspaceId", "actorId"), "source": ref("WaveformSource"), "algorithm": ref("WaveformAlgorithm"), "state": domain.Row{"type": "string", "enum": []string{"ready", "silent", "no-audio"}}, "audioStreams": domain.Row{"type": "array", "items": ref("WaveformAudioStream"), "maxItems": 64}, "streamIndex": nullable(index), "channelCount": boundedInt(0, 2), "sampleCount": sample, "levels": domain.Row{"type": "array", "items": ref("WaveformLevel"), "maxItems": 11}, "window": obj(domain.Row{"level": boundedInt(0, 10), "startBin": boundedInt(0, 337499), "binCount": boundedInt(0, 4096), "startSample": sample, "endSampleExclusive": sample}, "level", "startBin", "binCount", "startSample", "endSampleExclusive"), "channels": domain.Row{"type": "array", "items": ref("WaveformChannel"), "maxItems": 2}}, "schemaVersion", "kind", "scope", "source", "algorithm", "state", "audioStreams", "streamIndex", "channelCount", "sampleCount", "levels", "window", "channels")
	schemas["AssetWaveform"].(domain.Row)["description"] = "Immutable source waveform. silent means every sample in the entire successfully decoded selected stream is exactly zero; a quiet window in other audio remains ready. no-audio means no audio streams, with null streamIndex, zero channelCount/sampleCount, empty levels/channels and zero window extent. Ready/silent have selected index, one or two channels, positive actual sampleCount and 11 levels. min/max lengths equal window.binCount; last bin can be partial. Window beyond EOF is empty and clamped to EOF. Decode errors never return synthetic zeros. Sample clock is actual contiguous decoder output at 48 kHz (AAC priming removed, emitted tail retained), independent of clip trim/rate/volume."
	params := []domain.Row{{"name": "sha256", "in": "query", "required": true, "schema": sha}, {"name": "size", "in": "query", "required": true, "schema": boundedInt(1, domain.WaveformMaxBytes)}, {"name": "streamIndex", "in": "query", "schema": index, "description": "Global audio stream index; omitted selects lowest audio stream index and returns it explicitly. A specified absent/non-audio index fails."}}
	// The common strict object supplies all fields; these alternatives constrain
	// meaningful states without making silent/no-audio interchangeable.
	schemas["AssetWaveform"].(domain.Row)["oneOf"] = []domain.Row{
		{"properties": domain.Row{"state": domain.Row{"const": "no-audio"}, "streamIndex": domain.Row{"type": "null"}, "channelCount": domain.Row{"const": 0}, "sampleCount": domain.Row{"const": 0}, "audioStreams": domain.Row{"maxItems": 0}, "levels": domain.Row{"maxItems": 0}, "channels": domain.Row{"maxItems": 0}, "window": domain.Row{"properties": domain.Row{"binCount": domain.Row{"const": 0}, "startSample": domain.Row{"const": 0}, "endSampleExclusive": domain.Row{"const": 0}}}}},
		{"properties": domain.Row{"state": domain.Row{"enum": []string{"ready", "silent"}}, "streamIndex": index, "channelCount": boundedInt(1, 2), "sampleCount": boundedInt(1, domain.WaveformMaxSamples), "audioStreams": domain.Row{"minItems": 1}, "levels": domain.Row{"minItems": 11, "maxItems": 11}, "channels": domain.Row{"minItems": 1, "maxItems": 2}}},
	}
	for _, p := range []struct {
		name        string
		lo, hi, def int64
	}{{"level", 0, 10, 8}, {"startBin", 0, 337499, 0}, {"binCount", 1, 4096, 2048}} {
		s := boundedInt(p.lo, p.hi)
		s["default"] = p.def
		params = append(params, domain.Row{"name": p.name, "in": "query", "schema": s})
	}
	responses := domain.Row{"200": domain.Row{"description": "Authorized actual waveform; private no-store. No source or project mutation.", "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetWaveform")}}}}
	for code, description := range map[string]string{"400": "Invalid, duplicate or unknown query or non-audio stream selection", "401": "Session absent, expired or revoked", "404": "Asset not visible to current actor/workspace", "409": "Original SHA/size changed or checksum mismatch", "413": "Source exceeds 256 MiB, decoded duration exceeds 30 minutes, or streaming budget exceeded", "422": "Unsupported channel layout/nonzero or discontinuous clock, or failed decode; never silence", "429": "Two global or one per-actor concurrent request capacity exhausted; Retry-After: 1", "503": "Decoder unavailable or complete request exceeded 60 second deadline"} {
		responses[code] = domain.Row{"description": description}
	}
	paths["/assets/{assetID}/waveform"] = domain.Row{"get": domain.Row{"summary": "Read real per-channel source waveform from an authorized immutable asset", "description": "Only allowlisted query keys are accepted once. Multilevel min/max buckets contain 256*2^level samples at 48kHz, maximum 4096 bins per channel per response. Maximum original 256MiB and stream 30 minutes. Read-only in-memory derived cache is actor/workspace scoped (64MiB, 16 entries, 15min); membership, source identity and session are rechecked after read. Errors never masquerade as silence. No AI/provider requests, new assets, clip edits or render-plan changes.", "parameters": params, "responses": responses}}
}
