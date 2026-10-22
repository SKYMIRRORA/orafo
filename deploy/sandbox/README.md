# Fixed media inspection sandbox

The separate, opt-in offline Python profile is documented in [PYTHON.md](PYTHON.md).
It uses its own root, journal, profile digest and service identity; this page's
legacy media request and profile are unchanged.

This is the first product data plane, not a general shell endpoint. The daemon
accepts only frozen image/audio/video bytes and runs the fixed media inspector
under real Linux gVisor `runsc` with `systrap`, `network=none`, a non-root guest,
read-only allowlisted root/input, no capabilities, cgroup memory/CPU/PID limits with swap disabled,
bounded tmpfs scratch/output, and an independent cleanup-only wall watchdog.
There is no host-command or runc fallback.

The Windows API/worker connects to the trusted daemon. The guest receives no
service token, database URL, provider key, host project/home, or control socket.
Each operation gets one instance. Durable journal identity conflicts are rejected;
daemon restart preserves unknown executions and allows stopping their original
runtime identity. Capacity rejection is a durable failed/no-execution receipt.
Only writer-free sealed PNG/JSON results pass the independent source/digest/schema
and actual PNG decoder before the control layer may register report resources.
No Take, adoption, or timeline mutation occurs here.

## Build and prepare

1. Cross-build `backend/cmd/sandboxd` with `GOOS=linux CGO_ENABLED=0`.
2. Install gVisor from its [official installation artifact](https://gvisor.dev/docs/user_guide/install/),
   verify its official SHA512, and keep `runsc` and `gvisor-bin/` together. Do not
   register it in or restart the shared Docker daemon. Runtime installation and
   dependency builds happen outside the guest, never on an import error.
3. Export a **trusted dependency image** to a private staging directory. Run
   `prepare_rootfs.py --source STAGING --output NEW_GUEST_ROOT --guest-binary
   SANDBOXD --source-image-digest sha256:...` as Linux root. The script copies only
   ffmpeg/ffprobe and their resolved ELF dependencies, the fixed static guest,
   and two generated identity files. It copies no image environment, project,
   home, credentials, package manager, or shell. Staging is never mounted in a guest.
4. Measure all guest files/modes plus the runtime bundle with
   `sandboxd --make-profile --rootfs ABS_GUEST_ROOT --runsc ABS_RUNSC --root ABS_PRIVATE_DATA`.
   Save the returned JSON privately. Startup remeasures and rejects a mismatch;
   runtime upgrades require a new digest and challenge run.
5. Before first publication as well as every upgrade, build the test binary from
   the same source as the daemon and run the Linux tests with
   `ORAFO_SANDBOX_RUNSC_PROFILE=ABS_PROFILE_JSON`. A missing runtime/skip is not a
   publishable result. Keep the measured profile, dependency provenance, source
   hashes and actual challenge results together. Only publish `profileDigest`
   after this gate passes on the intended execution host.

The verified local implementation uses Ubuntu-22.04 on WSL2, gVisor
`release-20261012.0`, cgroup v2, and `--gofer-network-namespace=new` to avoid a
shared null-netns bind-mount residue. It does not require KVM or modifications
to Docker Desktop's runtime list. The launcher is privileged trusted code and
requires its own protected directory and cgroup/mount permissions.
The private data root must be persistent, root-owned and mode 0700. Keep the
runtime, guest root and profile under trusted ownership; untrusted users must not
be able to rewrite either an artifact or its expected digest. Digest measurement
does not replace trusted artifact distribution or provide hardware attestation.

## Authentication and start

The scripts `start_service.py` and `upgrade_service.py` are **local test helpers**.
They deliberately enable the loopback test profile; do not use them as production
service units. Production starts with the daemon command below and requires TLS
1.3, a verified client certificate, and the independent service token.

Provision these identities before starting:

- A server certificate/key with `serverAuth` and a DNS/IP SAN matching the exact
  hostname in `ORAFO_SANDBOX_URL`.
- An API/worker client certificate/key with `clientAuth`, signed by the dedicated
  client CA supplied to sandboxd. Restrict that CA's issuance to the trusted
  control services. The daemon verifies the certificate chain/EKU and token; it
  does not implement an additional per-SAN role allowlist.
- The server CA chain on each client, unless the server chain is already in the
  client's system trust store. There is no insecure certificate-verification mode.
- A cryptographically random service token containing at least 32 ASCII bytes,
  with **no trailing newline**. The server reads exact bytes. Store the token,
  TLS private keys and profile in private owner-only files (0600 on Linux, an
  explicit owner/SYSTEM ACL on Windows); never place them in the guest or web env.

Use a private bind address reachable only by the API/worker hosts and require
client certificates even when binding local loopback:

```text
sandboxd --profile /private/profile.json --listen ADDRESS \
  --token-file /private/service-token --tls-cert SERVER_CERT \
  --tls-key SERVER_KEY --client-ca CLIENT_CA
```

Configure **both the API and worker** before restarting them:

| Variable | Production requirement |
| --- | --- |
| `ORAFO_SANDBOX_URL` | Required `https://` URL with the server's matching SAN |
| `ORAFO_SANDBOX_TOKEN` | Required exact token, supplied privately to the process |
| `ORAFO_SANDBOX_PROFILE_DIGEST` | Required digest from the validated profile; used by the worker to freeze and verify effects |
| `ORAFO_SANDBOX_CERT_FILE` | Required path to the API/worker client certificate |
| `ORAFO_SANDBOX_KEY_FILE` | Required path to its client private key |
| `ORAFO_SANDBOX_CA_FILE` | Required for a private server CA; may be omitted only when the server chain is in system trust |
| `ORAFO_SANDBOX_TEST_PROFILE` | Must be absent/false in production |

Bad or incomplete TLS material fails closed; redirects are forbidden. Missing
URL/token makes the platform client unavailable, and missing worker profile
digest blocks execution. A configured endpoint with a failed TLS handshake can
produce an unknown original operation; fix the connection and query that same
ID rather than resending it. No missing setting authorizes host/runc fallback.

### Production startup and publication order

1. Prepare and validate the immutable runtime/root/profile and persistent private
   data root. Confirm Linux root can enforce the required cgroups and mounts.
2. Provision the dedicated certificates, exact token and host firewall rules.
   Keep all keys outside the guest root and mounts.
3. Start sandboxd with the production command and confirm its startup succeeds.
   Authenticate `GET /v1/capabilities` over mTLS and compare `profileDigest` to the
   validated artifact before exposing the method in the platform. For example,
   this smoke check reads secrets from files without printing them:

   ```python
   import json, os, ssl, urllib.request
   from pathlib import Path
   from urllib.parse import urlsplit
   class NoRedirect(urllib.request.HTTPRedirectHandler):
       def redirect_request(self, *args, **kwargs):
           return None
   assert urlsplit(os.environ["ORAFO_SANDBOX_URL"]).scheme == "https"
   context = ssl.create_default_context(cafile=os.environ.get("ORAFO_SANDBOX_CA_FILE"))
   context.minimum_version = ssl.TLSVersion.TLSv1_3
   context.load_cert_chain(os.environ["ORAFO_SANDBOX_CERT_FILE"], os.environ["ORAFO_SANDBOX_KEY_FILE"])
   token = Path(os.environ["SANDBOX_SMOKE_TOKEN_FILE"]).read_text()
   assert len(token) >= 32 and "\n" not in token and "\r" not in token
   request = urllib.request.Request(os.environ["ORAFO_SANDBOX_URL"].rstrip("/") + "/v1/capabilities",
       headers={"Authorization": "Bearer " + token})
   opener = urllib.request.build_opener(urllib.request.HTTPSHandler(context=context), NoRedirect())
   with opener.open(request, timeout=10) as response:
       capability = json.load(response)
   assert capability["profileDigest"] == os.environ["ORAFO_SANDBOX_PROFILE_DIGEST"]
   print(json.dumps({"profileDigest": capability["profileDigest"], "network": capability["network"]}))
   ```

4. Set the client configuration table above on the API and worker, then restart
   those trusted services. Verify the platform's original-ID inspection and one
   controlled report run before allowing wider use.
5. For upgrades, close new admission, reconcile/stop outstanding operations by
   their original IDs, retain the journal/data root, install a newly validated
   immutable bundle, repeat mTLS probing, then publish its digest to both clients.
   Keep old receipts and provenance; never recreate an unknown operation because
   a binary or profile changed. Stopping a daemon PID alone is not a guest
   termination receipt.

The guest's egress policy is always `network=none`; no DNS, proxy or provider
allowlist is enabled by this profile. The trusted host may need controlled HTTPS
access during separate artifact/package preparation. That does not grant guest
egress. During execution, expose only the authenticated control endpoint to the
API/worker network; sandboxd needs no provider or database route. The current
evidence validates the local loopback test deployment, not a remotely operated
mTLS/PKI rollout, certificate rotation, or multi-host failover.

Only the explicit local test profile permits plaintext loopback:
`ORAFO_SANDBOX_TEST_PROFILE=true` on both ends and `--test-loopback` on sandboxd.
Remote plaintext is refused. `start_service.py` starts this test daemon using a
private token file and writes nonsecret PID/profile/endpoint metadata; it never
prints the token. To upgrade, first verify the exact recorded Linux PID/executable,
stop only that daemon, retain its journal, install the newly measured binary/root,
and refresh the API/worker's frozen digest. Existing operation IDs keep their old
receipts; an upgrade must not recreate them.

## Internal API

- `POST /v1/operations`: `sandbox.Request` with operationId and manifest of
  registered assetId, sha256, mediaType and exact base64 data.
- `GET /v1/operations/{id}`: durable original operation status/result.
- `POST /v1/operations/{id}/cancel`: stop intent; `cancelling` and `unknown` do not
  assert termination. `terminationProven` is returned only after runtime absence
  and cleanup have been checked.
- `GET /v1/capabilities`: authenticated fixed profile/digest and input limits.

Inputs are 1–16 files, each at most 64 MiB and at most 256 MiB total. The profile
allows MP4/WebM, WAV/MP3/FLAC/OGG, PNG/JPEG. Output is a bounded report and a 240×136
tile per video/image; audio-only has an explicit neutral placeholder, no waveform.
Technical stream/duration observations do not assert creative quality or continuity.

## Tests and evidence

`go test ./internal/sandbox ./cmd/sandboxd` verifies the portable contract. On Linux,
set `ORAFO_SANDBOX_RUNSC_PROFILE` to an actually installed and measured profile and
run the sandbox package tests. Setting `ORAFO_SANDBOX_EVIDENCE_DIR` saves actual
challenge and daemon-crash evidence. Absent runtime tests explicitly skip and must
not count as an isolation pass.

The real challenge uses a separate test-only root/binary, not the product profile.
It tests denied host paths/token/socket, zero capabilities, no network connections,
read-only mounts after deliberately relaxing DAC, real memory allocation/fork/tmpfs
exhaustion, bounded infinite logs, and killing an active daemon followed by bounded
watchdog cleanup, journal restart, original-ID stop, and no second execution.
The product inspector never exposes this test entrypoint over HTTP.

Source-generation/authorization/contains publication fences belong to the Go
Harness and asset bridge. The data plane is not a second authority for project
permissions, task completion, snapshots, external effects, or provider billing.
