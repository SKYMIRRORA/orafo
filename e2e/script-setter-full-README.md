# Owned full-App script setter regression

This opt-in runner uses the actual static App and Workbench, actual HTTP API, a real PostgreSQL database, an actual Temporal worker and Runtime Run, and a loopback fake text provider. It does not replace App callbacks or mock API replies. It verifies two distinct candidates written to the same script, original ordinary input preservation, and refresh without new generation. It does not assess creative quality or enable paid providers.

Prepare a **dedicated** database whose name starts with `setterui` or `script_setter_full_`, and a dedicated Temporal namespace starting with `script-setter-full-`. The scripts do not create or stop database/Temporal services. The caller must own those resources. Do not use a shared ORAFO database, default namespace, or normal development service ports.

From the repository root, set these variables in both terminals. Use a synthetic account and a test-only password. Keep database credentials out of Git and terminal transcripts.

```powershell
$env:ORAFO_FULLTEST_DATABASE_URL = '<dedicated loopback PostgreSQL URL>'
$env:ORAFO_FULLTEST_TEMPORAL_ADDRESS = '<loopback-host:port>'
$env:ORAFO_FULLTEST_TEMPORAL_NAMESPACE = 'script-setter-full-your-test-id'
$env:ORAFO_FULLTEST_API_PORT = '18871'
$env:ORAFO_FULLTEST_WEB_PORT = '5188'
$env:ORAFO_FULLTEST_PROVIDER_PORT = '18879'
$env:ORAFO_FULLTEST_OUTPUT = '.local/script-setter-v2/full-app-your-test-id'
$env:ORAFO_FULLTEST_ACTOR_NAME = 'setter-full-your-test-id'
$env:ORAFO_FULLTEST_ACTOR_PASSWORD = '<10 to 72 character test-only password>'
```

The Windows runner requires Go, the repository's installed Node dependencies, and Playwright's Edge channel. `ORAFO_FULLTEST_BROWSER` may select another installed Playwright Chromium channel. The source build must stay unchanged for the duration of acceptance.

In terminal 1:

```powershell
node e2e/script-setter-full-server.mjs
```

The server builds API/worker/migrate and a static App into the named `.local` output, migrates only the explicit database, and starts only its own API, worker and fake-provider/static-App listeners. It whitelists inherited operating-system variables, supplies a fresh loopback fake token, and disables every media provider. No `.env` file or configured provider key is loaded. An occupied test port aborts without stopping its owner.

In terminal 2:

```powershell
node e2e/script-setter-full.mjs
```

The browser signs into the synthetic account through real auth. It provisions complimentary fixture membership in that explicit database through the API binary's config-only command; real Meter and admission checks stay enabled. For a reused test database, supply the existing synthetic account and password. A fresh provider process is required for each acceptance run.

Evidence, screenshots, request bodies, original Run/application IDs, source hashes and results remain only in the named `.local` directory. They must not be committed. `report.json` is written only after all assertions pass. `failure.json` and the trace preserve a failure. PostgreSQL rows or creative quality are not inferred from screenshots; the Run's actual terminal state, step and original receipt are checked through HTTP, while the fake provider independently captures each real request.

Stop terminal 1 with Ctrl+C when finished. It stops only children it started and closes its own listeners. Preserve the owned database, namespace and evidence for diagnosis; the runner does not delete them.
