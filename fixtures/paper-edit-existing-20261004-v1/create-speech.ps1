$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$fixtureDirectory = $PSScriptRoot
$fixtureSegments = @(
    @{ Name = 'opening'; Text = 'Keep the opening.'; StartTick = 0; EndTick = 4000 },
    @{ Name = 'deleted'; Text = 'Delete this line.'; StartTick = 4000; EndTick = 6000 },
    @{ Name = 'ending'; Text = 'Keep the ending.'; StartTick = 6000; EndTick = 12000 }
)
foreach ($fixtureSegment in $fixtureSegments) {
    $fixtureOutput = Join-Path $fixtureDirectory ($fixtureSegment.Name + '.wav')
    if (Test-Path -LiteralPath $fixtureOutput) { throw 'Fixture output already exists; preserve it.' }
}
$fixtureSynthesizer = [System.Speech.Synthesis.SpeechSynthesizer]::new()
try {
    $fixtureSynthesizer.SelectVoice('Microsoft Zira Desktop')
    $fixtureSynthesizer.Rate = 0
    $fixtureSynthesizer.Volume = 100
    $fixtureFormat = [System.Speech.AudioFormat.SpeechAudioFormatInfo]::new(48000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
    foreach ($fixtureSegment in $fixtureSegments) {
        $fixtureOutput = Join-Path $fixtureDirectory ($fixtureSegment.Name + '.wav')
        $fixtureSynthesizer.SetOutputToWaveFile($fixtureOutput, $fixtureFormat)
        $fixtureSynthesizer.Speak($fixtureSegment.Text)
        $fixtureSynthesizer.SetOutputToNull()
    }
} finally {
    $fixtureSynthesizer.Dispose()
}
@{ passed = $true; providerCalls = 0; voice = 'Microsoft Zira Desktop'; syntheticSpeech = $true; segments = $fixtureSegments } | ConvertTo-Json -Depth 5
