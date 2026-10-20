package media

import (
	"math"
	"strings"
	"testing"
)

func TestInterviewMethodAudioMeterV1SupportedHostFooter(t *testing.T) {
	// Summary and footer formats copied from the actual host 8.1.2 diagnostic,
	// evidence/interview-method-20261008-v1/audio-meter-host-v1.log. Numeric oracle
	// remains the original -23dB synthetic PCM parser fixture.
	summary := "[Parsed_ebur128_0] Summary:\n Integrated loudness:\n I: -23.0 LUFS\n Threshold: -33.0 LUFS\n Loudness range:\n LRA: 0.0 LU\n Threshold: -43.0 LUFS\n LRA low: -23.0 LUFS\n LRA high: -23.0 LUFS\n True peak:\n Peak: -23.0 dBFS\n"
	footer := "[out#0/null @ 00000276d56c7e00] video:0KiB audio:562KiB subtitle:0KiB other streams:0KiB global headers:0KiB muxing overhead: unknown\nsize=N/A time=00:00:06.00 bitrate=N/A speed= 512x elapsed=0:00:00.01\n"
	stats := audioPCMStatsV1{nonzero: true, peak: math.Pow(10, -23.0/20)}
	for name, tail := range map[string]string{"windows-8.1": footer, "linux": strings.Replace(strings.Replace(footer, "00000276d56c7e00", "0x276d56c7e00", 1), " elapsed=0:00:00.01", "", 1)} {
		t.Run(name, func(t *testing.T) {
			r, e := parseAudioMeterV1(summary+tail, stats, 6*48000)
			if e != nil || r.IntegratedLUFS == nil || *r.IntegratedLUFS != -23 || r.TruePeakDBTP == nil || *r.TruePeakDBTP != -23 {
				t.Fatal(e, r)
			}
		})
	}
	for name, broken := range map[string]string{"extra-text": summary + footer + "forged complete", "malformed-pointer": summary + strings.Replace(footer, "00000276d56c7e00", "not-address", 1), "malformed-elapsed": summary + strings.Replace(footer, "elapsed=0:00:00.01", "elapsed=unknown", 1), "incomplete": summary[:len(summary)-25] + footer, "duplicate": summary + footer + summary, "wrong-unit": strings.Replace(summary, "dBFS", "dBTP", 1) + footer} {
		t.Run(name, func(t *testing.T) {
			if _, e := parseAudioMeterV1(broken, stats, 6*48000); e == nil {
				t.Fatal("unverifiable measurement accepted")
			}
		})
	}
}
