# Starts only the isolated API/worker. See docs/testing/personal-agent-e2e.md.
$ErrorActionPreference = 'Stop'
$agentRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$agentBackend = Join-Path $agentRoot 'backend'
$agentBin = Join-Path $agentBackend '.bin/personal-agent-e2e'
$agentContainer = 'orafo-personal-memory-test-20261018'
$agentNamespace = 'orafo-personal-rebuild-20261018'

function Get-AgentListeners([int]$Port) {
    @(Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue)
}

foreach ($agentCommand in @('go', 'docker')) {
    if (-not (Get-Command $agentCommand -ErrorAction SilentlyContinue)) { throw "Missing $agentCommand; see docs/testing/personal-agent-e2e.md." }
}
if (@(Get-AgentListeners 8792).Count) { throw 'Port 8792 is already in use. Do not stop or replace its owner; check the existing test processes first.' }
foreach ($agentPort in @(8808, 5174, 55440, 7240)) {
    if (-not @(Get-AgentListeners $agentPort).Count) { throw "Required service on loopback port $agentPort is missing; start it using docs/testing/personal-agent-e2e.md." }
}
$agentFixture = Invoke-RestMethod -Uri 'http://127.0.0.1:8808/__mock/requests' -TimeoutSec 5
if (-not ($agentFixture.PSObject.Properties.Name -contains 'text') -or -not ($agentFixture.PSObject.Properties.Name -contains 'images')) { throw 'Port 8808 is not the personal-agent HTTP fixture.' }
$agentWeb = Invoke-WebRequest -Uri 'http://localhost:5174/' -UseBasicParsing -TimeoutSec 5
if ($agentWeb.Content -notmatch '@vite/client|<title>[^<]*ORAFO') { throw 'Port 5174 is not the expected ORAFO test frontend.' }
$agentInspect = & docker inspect $agentContainer 2>$null
if ($LASTEXITCODE -ne 0) { throw "Missing dedicated PostgreSQL container $agentContainer; do not reuse a shared database." }
$agentContainerInfo = @($agentInspect | ConvertFrom-Json)[0]
$agentBindings = @($agentContainerInfo.NetworkSettings.Ports.'5432/tcp')
if (-not $agentContainerInfo.State.Running -or $agentBindings.Count -ne 1 -or $agentBindings[0].HostIp -ne '127.0.0.1' -or $agentBindings[0].HostPort -ne '55440') { throw 'Dedicated PostgreSQL must be running and bound only to 127.0.0.1:55440.' }
$agentDatabase = & docker exec $agentContainer psql -U orafo -d orafo_personal_rebuild -tAc 'SELECT current_database()'
if ($LASTEXITCODE -ne 0 -or ($agentDatabase -join '').Trim() -ne 'orafo_personal_rebuild') { throw 'Dedicated database orafo_personal_rebuild is missing.' }
& docker exec orafo-v1-temporal-1 temporal operator namespace describe $agentNamespace --address 127.0.0.1:7233 | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Missing dedicated Temporal namespace $agentNamespace; see the reproduction document." }

$agentReceiptPath = Join-Path $agentBin 'processes.json'
if (Test-Path -LiteralPath $agentReceiptPath) {
    $agentPrevious = Get-Content -LiteralPath $agentReceiptPath -Raw | ConvertFrom-Json
    foreach ($agentKind in @('api', 'worker')) {
        if ($agentPrevious.$agentKind -and (Get-Process -Id $agentPrevious.$agentKind -ErrorAction SilentlyContinue)) { throw 'A recorded API/worker PID is still alive. Check processes.json and stop only the recorded test executable before restarting.' }
    }
}
New-Item -ItemType Directory -Path $agentBin -Force | Out-Null
Push-Location $agentBackend
try {
    & go build -o ($agentBin + [IO.Path]::DirectorySeparatorChar) ./cmd/api ./cmd/worker
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed; no API or worker was started.' }
} finally { Pop-Location }

# Never read local provider credentials. Both configured providers are synthetic
# and fixed to the loopback HTTP fixture, as in the verified acceptance setup.
Get-ChildItem Env: | Where-Object { $_.Name -match '^ORAFO_(TEXT|IMAGE|VIDEO|TTS|ASR)_' } | ForEach-Object { [Environment]::SetEnvironmentVariable($_.Name, '', 'Process') }
$env:DATABASE_URL = 'postgres://orafo@127.0.0.1:55440/orafo_personal_rebuild?sslmode=disable&pool_max_conns=4'
$env:ORAFO_PROFILE = 'test'
$env:ORAFO_DEV_MEMBERSHIP_USER = ''
$env:ORAFO_DEV_CAP_IMAGES = '0'
$env:ORAFO_API_ADDR = '127.0.0.1:8792'
$env:ORAFO_DATA_DIR = Join-Path $agentBackend '.data/personal-agent-rebuild-test'
$env:ORAFO_MIGRATIONS_DIR = Join-Path $agentBackend 'migrations'
$env:TEMPORAL_ADDRESS = '127.0.0.1:7240'
$env:TEMPORAL_NAMESPACE = $agentNamespace
$env:ORAFO_ALLOWED_ORIGINS = 'http://localhost:5174,http://127.0.0.1:5174'
$env:ORAFO_IMAGE_ENDPOINT = 'http://127.0.0.1:8808/v1/image_generation'
$env:ORAFO_IMAGE_MODEL = 'image-01'
$env:ORAFO_IMAGE_API_KEY = 'personal-agent-test-only'
$env:ORAFO_IMAGE_PROTOCOL = 'minimax'
$env:ORAFO_IMAGE_RESPONSE_FORMAT = 'base64'
$env:ORAFO_TEXT_ENDPOINT = 'http://127.0.0.1:8808/v1/chat/completions'
$env:ORAFO_TEXT_MODEL = 'MiniMax-M3'
$env:ORAFO_TEXT_API_KEY = 'personal-agent-test-only'
$env:ORAFO_ALLOW_HTTP_PROVIDER = 'true'
New-Item -ItemType Directory -Path $env:ORAFO_DATA_DIR -Force | Out-Null
$agentStamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$agentLogs = @{}
foreach ($agentKind in @('api', 'worker')) {
    $agentLogs[$agentKind] = @{ stdout = Join-Path $agentBin "$agentKind-$agentStamp.log"; stderr = Join-Path $agentBin "$agentKind-$agentStamp.err.log" }
}
$agentStarted = @{}
$agentProcesses = @{ api = $null; worker = $null; binaryDir = $agentBin; logs = $agentLogs; postgresContainer = $agentContainer; temporalNamespace = $agentNamespace; database = 'orafo_personal_rebuild'; port = 8792 }
try {
    foreach ($agentKind in @('api', 'worker')) {
        $agentProcess = Start-Process -FilePath (Join-Path $agentBin "$agentKind.exe") -WorkingDirectory $agentBackend -WindowStyle Hidden -PassThru -RedirectStandardOutput $agentLogs[$agentKind].stdout -RedirectStandardError $agentLogs[$agentKind].stderr
        $agentStarted[$agentKind] = $agentProcess
        $agentProcesses[$agentKind] = $agentProcess.Id
        $agentProcesses | ConvertTo-Json | Set-Content -LiteralPath $agentReceiptPath -Encoding utf8
    }
} catch { throw "Test startup failed. API PID=$($agentProcesses.api), worker PID=$($agentProcesses.worker). Logs: $($agentLogs | ConvertTo-Json -Compress). Receipt: $agentReceiptPath. No process was stopped. $($_.Exception.Message)" }

$agentFailureInfo = "API PID=$($agentProcesses.api), worker PID=$($agentProcesses.worker). Logs: $($agentLogs | ConvertTo-Json -Compress). Receipt: $agentReceiptPath. No process was stopped."
$agentDeadline = [DateTime]::UtcNow.AddSeconds(60)
$agentReady = $false
while ([DateTime]::UtcNow -lt $agentDeadline) {
    foreach ($agentKind in @('api', 'worker')) {
        $agentStarted[$agentKind].Refresh()
        if ($agentStarted[$agentKind].HasExited) { throw "Test $agentKind exited before readiness. $agentFailureInfo" }
    }
    $agentSecondsLeft = [int][Math]::Floor(($agentDeadline - [DateTime]::UtcNow).TotalSeconds)
    if ($agentSecondsLeft -lt 1) { break }
    $agentApiReady = $false
    try {
        $agentHealth = Invoke-WebRequest -Uri 'http://127.0.0.1:8792/health/ready' -UseBasicParsing -TimeoutSec ([Math]::Min(3, $agentSecondsLeft))
        $agentApiReady = $agentHealth.StatusCode -eq 200
    } catch { $agentApiReady = $false }
    $agentWorkerReady = [bool](Select-String -LiteralPath @($agentLogs.worker.stdout, $agentLogs.worker.stderr) -Pattern 'ORAFO durable creative worker ready' -SimpleMatch -ErrorAction SilentlyContinue | Select-Object -First 1)
    if ($agentApiReady -and $agentWorkerReady) { $agentReady = $true; break }
    $agentSleepMs = [int][Math]::Max(0, [Math]::Min(500, ($agentDeadline - [DateTime]::UtcNow).TotalMilliseconds))
    if ($agentSleepMs -gt 0) { Start-Sleep -Milliseconds $agentSleepMs }
}
foreach ($agentKind in @('api', 'worker')) {
    $agentStarted[$agentKind].Refresh()
    if ($agentStarted[$agentKind].HasExited) { throw "Test $agentKind exited before readiness. $agentFailureInfo" }
}
if (-not $agentReady) { throw "API readiness and worker ready log were not both observed within 60 seconds. $agentFailureInfo" }
Write-Output "Personal-agent test API and worker ready. API PID=$($agentProcesses.api), worker PID=$($agentProcesses.worker). Receipt: $agentReceiptPath"
