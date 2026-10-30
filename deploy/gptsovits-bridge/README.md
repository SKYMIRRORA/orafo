# ORAFO GPT-SoVITS preset bridge

This opt-in local service translates the ORAFO `voice` identifier into an operator-owned reference preset. It is the endpoint for `backend/internal/gateway/sovits_tts.go`. The stock [GPT-SoVITS api_v2](https://github.com/RVC-Boss/GPT-SoVITS/blob/main/api_v2.py) requires `ref_audio_path` and `prompt_lang`, and returns binary WAV; it does **not** implement ORAFO's private JSON/base64 protocol.

No engine, model weights, references or credentials are bundled. Python 3.11+ and a fixed FFmpeg executable are required. The engine, bridge and ORAFO backend must share a trusted host; both HTTP services bind to loopback. Default ORAFO configuration leaves `audio.sovits` unavailable. Configured capability is not proof of engine health, GPU quality, authorized voice material, deployment or user acceptance.

## Operator configuration

1. Install and pin GPT-SoVITS, model weights and inference configuration. Record their SHA-256 hashes and licenses. Start its official API on loopback, for example `python api_v2.py -a 127.0.0.1 -p 9880 -c GPT_SoVITS/configs/tts_infer.yaml`. Do not expose its control or model-switch endpoints. The bridge only calls `/tts`; it cannot verify a separate operator changing live engine weights. Stop accepting new requests before such a change, then restart with a new `--engine-version` and re-prepare ORAFO quotes.
2. Use a private reference directory and JSON outside the repository. Both bridge and engine must be able to read the same absolute reference paths. Reference files must be immutable to untrusted users. Each voice needs authorized material and a matching reference transcript. Example `/srv/orafo-private/sovits/presets.json`:

   ```json
   {
     "schemaVersion": 1,
     "voices": {
       "narrator": {
         "ref_audio_path": "narrator.wav",
         "prompt_lang": "zh",
         "prompt_text": "参考音频中实际说出的台词。"
       }
     }
   }
   ```

   Relative paths resolve under `--reference-root`. Existing regular files must stay inside that root (at most 16 MiB each); file symlinks, URLs and missing files are rejected. Voice identifiers use letters, digits, space, `_` or `-`, at most 100 UTF-8 bytes; 1–128 presets are allowed. Reference content is hashed at startup and rechecked before dispatch. A preset supplies only the native reference fields; callers cannot supply paths, URLs, weights, flags or engine controls.
3. Generate one random base64url token (32–256 characters) into a private service environment as `ORAFO_SOVITS_BRIDGE_TOKEN`. Do not place it on a command line, in Git or in handoffs. Run the bridge with persistent private state:

   ```sh
   python3 deploy/gptsovits-bridge/bridge.py \
     --upstream http://127.0.0.1:9880 \
     --engine-version '<pinned-code+weights+config-revision>' \
     --presets /srv/orafo-private/sovits/presets.json \
     --reference-root /srv/orafo-private/sovits/refs \
     --state /srv/orafo-private/sovits/bridge-state \
     --ffmpeg /usr/bin/ffmpeg --host 127.0.0.1 --port 9881
   ```

   No configuration means startup exits without listening. Only loopback origins and binding addresses are accepted; upstream redirects and host proxy environment variables are not used. Startup prints a nonsecret `basePath` such as `/v1/<64-hex-digest>`, with `liveVerified:false`. The digest binds presets/reference hashes, fixed FFmpeg hash, explicit engine revision, origin, token hash and persistent journal instance. Missing/replaced state or any configuration change produces a different URL; retain the original URL/state to reconcile old operations. Do not reuse an old digest after deleting state.
4. Configure ORAFO's API **and worker** with the printed bridge path:

   ```text
   ORAFO_SOVITS_BASE_URL=http://127.0.0.1:9881/v1/<printed-digest>
   ORAFO_SOVITS_API_KEY=<same private bridge token>
   ORAFO_SOVITS_VOICES=narrator
   ORAFO_ALLOW_HTTP_PROVIDER=true
   ```

   The base URL is the bridge, not port 9880. Token and versioned loopback path are required. Existing ORAFO channel fingerprints freeze the full URL for quote/Run preparation; no new public request fields or price override are added. Restart/deployment still follows the project's single deployment owner and explicit deployment scope.

## Protocol and limits

Authenticated requests use `Authorization: Bearer <token>`, `X-ORAFO-Sovits-Protocol: presets-v1` and the original `X-Client-Request-Id`. `POST <basePath>/tts` accepts exactly:

```json
{"text":"你好。","text_lang":"zh","voice":"narrator","media_type":"base64","sample_rate":24000}
```

Text is 1–2000 characters, language `zh` or `en`, sample rate 8000/16000/24000/32000/48000, WAV only; JSON is at most 16 KiB. The bridge sends stock `/tts` the preset reference path/language/transcript, text/language, `media_type: wav` and `streaming_mode: false`. Native responses must be a recognized WAV MIME type, RIFF-complete, 16-bit mono/stereo PCM, 8–48 kHz, at most 8 MiB and ten minutes. A fixed FFmpeg command resamples PCM to the approved rate when needed; it accepts raw PCM on stdin and has no caller flags or shell. Audio and the resulting JSON envelope remain bounded. Native network/body processing has an 80-second default deadline; conversion has a 15-second timeout; Go has a maximum 120-second request timeout. Stopping the client does not prove native inference stopped.

Success returns `{"code":0,"data":{"audio":"<base64 WAV>","sample_rate":24000,"duration":0.1}}` plus the protocol header. Go validates the WAV and actual sample rate; it derives duration from the file rather than trusting declared duration. It never sends the audio straight into adoption or publication. Price SKU `speech.sovits.local` and version `sovits-local-2026-10-30` remain unchanged; a local engine does not bypass ORAFO's price/quote/budget/Run gates or imply zero user credits.

## Original-operation recovery

The private SQLite journal commits a dispatch marker **before** the one native POST and stores successful original WAV bytes before replying. The original operation ID plus request digest is immutable. Duplicate successful POSTs return the stored bytes without another engine request; changed bodies return 409. `GET <basePath>/operations/<original-id>` reads the same receipt and never calls the engine. `GET /health` only reports configuration and `liveVerified:false`; both reads require the same token and protocol header.

Native explicit 4xx rejection is `confirmed_failed`. Network errors, 5xx, redirects, malformed MIME/WAV, response loss and interrupted dispatch remain `unknown_outcome`; neither an original retry nor a restart sends a second native POST for that operation. Unknown receipts are never relabeled as success, cancelled or definitely failed. A bridge response lost after journal success can be recovered by the original GET. A lost native response cannot be reconstructed; preserve the original ORAFO Run/operation and journal for operator reconciliation. This bridge does not add automatic Runtime retry, refund, recovery adoption or a new public reconciliation endpoint.

Go persists the original operation, channel fingerprint and canonical request digest in the protected Runtime attempt before its single bridge POST. `ResumeProvider` retrieves only `GET <basePath>/operations/<original-id>`, using that original request and configuration. The GET sends `X-ORAFO-Sovits-Request-SHA256`; this bridge compares it with the immutable journal request digest and echoes that digest in its response. Go requires the echo before using either successful audio or the journal's explicit original rejection. An older bridge that ignores the header cannot silently satisfy automatic recovery. Operator GETs without this optional header remain supported.

A cached successful response is validated with the same WAV/rate limits and becomes one unselected candidate through the existing Runtime sink. Missing or changed configuration/request identity, 404, 202, mismatched digest, malformed output and an unknown journal entry remain pending on the original operation; none creates another POST. Only the exact journal `ORIGINAL_REQUEST_REJECTED` receipt can settle a recovery as confirmed failed. Old Go receipts without a stored request digest remain available for manual reconciliation and are not retroactively assigned a binding. Historical unknown operations without any provider ticket remain unknown and never gain a new ticket or request digest. This code does not enable the engine, deploy a shared service, approve fees or adopt an output.

Journal capacity defaults to 32 lifetime operations, configurable 1–256. New operations stop when full or when free space is under 32 MiB; existing receipt reads still work. It is a bounded pilot journal, not the billing ledger or an automatic retention service. Preserve its directory (including SQLite sidecars) and original audio under the operator's private data policy. Do not delete unknown entries to make room, run multiple bridge processes against the same state, reset state to repeat an operation, or commit state/references/test artifacts to Git. Archive/rotate only after original operations have been reconciled and a new versioned configuration is prepared.

## Local verification

```sh
cd deploy/gptsovits-bridge
python3 -m unittest -v
# Optional executable override: ORAFO_TEST_FFMPEG=/fixed/path/ffmpeg
```

The tests require FFmpeg and fail if absent. They use an ephemeral strict stock-API simulator returning binary WAV, test actual resampling, invalid presets/paths/auth/limits, lost responses, restart/cache integrity, request-digest binding and no second native POST. Slowly dripped response headers must be interrupted by the overall watchdog; its connection/timer is released and the original operation remains unknown without another POST. Complete `Connection: close` audio still succeeds. Go's `go test ./internal/gateway -run Sovits -count=1` verifies private bridge controls, the >2 MiB JSON regression, durable pre-dispatch identity, lost-response GET recovery, old/mismatched bridge rejection and conservative response classification. With an isolated `ORAFO_TEST_DATABASE_URL`, `go test -p 1 ./internal/harness -run Sovits -count=1` exercises the actual Runtime checkpoint, restart retrieval, private digest redaction, single attempt and unselected candidate. These tests incur no real GPU or supplier calls and do not establish live synthesis quality or shared deployment acceptance.
