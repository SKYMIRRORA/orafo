package gateway

import (
	"os"
	"strings"
)

// Production chooses a complete channel before capability checks, quotation and
// the original Run/Attempt admission. It never changes account after a POST.
// Endpoint/model defaults are deliberately absent: a saved key alone cannot
// enable a provider or replace the model the operator explicitly configured.
func configureBillingChannels(g *Gateway) {
	g.billingTracks = make(map[string]DualTrack)
	g.billingPrimaries = make(map[string]Channel)
	bind := func(capability, prefix, vendor string, current *Channel, preferPaygo bool) {
		g.billingPrimaries[capability] = *current
		track := explicitBillingTrack(prefix, vendor, *current, preferPaygo)
		if channelValid(*current) && KeyHostCompatible(current.APIKey, current.Endpoint) {
			g.billingTracks[capability] = track
			return // Preserve a complete explicitly configured primary account.
		}
		for _, candidate := range track.Ordered(current.Model) {
			// A secondary override cannot silently change the admitted model.
			if current.Model != "" && candidate.Channel.Model != current.Model {
				continue
			}
			*current = candidate.Channel
			break
		}
		g.billingTracks[capability] = track
		if !KeyHostCompatible(current.APIKey, current.Endpoint) {
			current.APIKey = ""
		}
	}
	bind("text.generate", "ORAFO_TEXT", textChannelVendor(g.Text), &g.Text, false)
	if g.ImageProtocol == "minimax" {
		bind("image.generate", "ORAFO_IMAGE", "minimax", &g.Image, false)
	}
	bind("audio.asr", "ORAFO_ASR", "minimax", &g.ASR, false)
	if g.VideoProtocol == "" || g.VideoProtocol == "minimax" || g.VideoProtocol == "minimax-hailuo" {
		bind("video.generate", "ORAFO_VIDEO", "minimax", &g.Video, true)
	}
	if g.SpeechProtocol == "dashscope" {
		bind("audio.tts", "ORAFO_TTS", "dashscope", &g.Speech, false)
	}
	bind("audio.dictate", "ORAFO_DICTATION", "dashscope", &g.Dictation, false)
	bind("image.qwen", "ORAFO_QWEN_IMAGE", "dashscope", &g.QwenImage, false)
	bind("audio.minimax-hd", "ORAFO_AUDIO_MINIMAX", "minimax", &g.AudioMinimax, false)
}

func textChannelVendor(c Channel) string {
	model, host := strings.ToLower(c.Model), endpointHostname(c.Endpoint)
	if strings.HasPrefix(model, "qwen") || host == dashscopePaygoHost || strings.HasSuffix(host, ".maas.aliyuncs.com") || strings.HasSuffix(host, ".dashscope.aliyuncs.com") {
		return "dashscope"
	}
	return "minimax"
}

func explicitBillingTrack(prefix, vendor string, primary Channel, preferPaygo bool) DualTrack {
	d := DualTrack{Vendor: vendor, PreferPaygo: preferPaygo}
	if mode := classifySlotKey(vendor, primary.APIKey); mode == BillingSubscription {
		d.Subscription = primary
	} else if mode == BillingPaygo {
		d.Paygo = primary
	}
	for _, side := range []string{"PAYGO", "SUBSCRIPTION"} {
		ch := Channel{
			Endpoint: firstNonEmpty(os.Getenv(prefix+"_"+side+"_ENDPOINT"), primary.Endpoint),
			Model:    exactEnvOrDefault(os.Getenv(prefix+"_"+side+"_MODEL"), primary.Model),
			APIKey:   strings.TrimSpace(os.Getenv(prefix + "_" + side + "_API_KEY")), AllowHTTP: primary.AllowHTTP,
		}
		// A global token key can only supply a credential for an explicitly
		// configured token endpoint. It does not invent an endpoint or model.
		if side == "SUBSCRIPTION" && vendor == "dashscope" && ch.APIKey == "" && (primary.Endpoint != "" || os.Getenv(prefix+"_SUBSCRIPTION_ENDPOINT") != "") {
			ch.APIKey = strings.TrimSpace(os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY"))
			ch.Endpoint = firstNonEmpty(os.Getenv(prefix+"_SUBSCRIPTION_ENDPOINT"), os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT"))
		}
		mode := classifySlotKey(vendor, ch.APIKey)
		if side == "PAYGO" && mode == BillingPaygo {
			d.Paygo = ch
		}
		if side == "SUBSCRIPTION" && mode == BillingSubscription {
			d.Subscription = ch
		}
	}
	return d
}

func (g *Gateway) configuredBillingModes(capability string) ([]string, string) {
	var active Channel
	switch capability {
	case "text.generate":
		active = g.Text
	case "image.generate", "image.live":
		active, capability = g.Image, "image.generate"
	case "audio.asr":
		active = g.ASR
	case "audio.dictate":
		active = g.Dictation
	case "video.generate":
		active = g.Video
	case "audio.tts":
		active = g.Speech
	case "image.qwen", "image.qwen-pro":
		active, capability = g.QwenImage, "image.qwen"
	case "audio.minimax-hd", "audio.minimax-turbo", "audio.minimax-2.6-hd", "audio.minimax-2.6-turbo":
		active, capability = g.AudioMinimax, "audio.minimax-hd"
	default:
		return nil, ""
	}
	track, exists := g.billingTracks[capability]
	if !exists || !channelValid(active) {
		return nil, ""
	}
	modes := []string{}
	for _, candidate := range track.Ordered(active.Model) {
		if candidate.Channel.Model == active.Model {
			modes = append(modes, string(candidate.Mode))
		}
	}
	mode := classifySlotKey(track.Vendor, active.APIKey)
	if mode == BillingUnknown {
		return nil, ""
	}
	// The active configured account may have been restored after the optional
	// track snapshot was built. Its read-only projection must always contain
	// the mode of the channel that admission will actually fingerprint.
	found := false
	for _, configured := range modes {
		found = found || configured == string(mode)
	}
	if !found {
		if mode == BillingSubscription {
			modes = append([]string{string(mode)}, modes...)
		} else {
			modes = append(modes, string(mode))
		}
	}
	return modes, string(mode)
}

// A receipt may have been accepted through a secondary before the primary key
// was restored. Locate only its exact account/model fingerprint, on a copy;
// never send a POST, mutate the shared Gateway or guess another account.
func (g *Gateway) billingReceiptGateway(r Request, fingerprint string) *Gateway {
	capability := "video.generate"
	if r.Modality == "speech" {
		capability = "audio.tts"
		if r.Speech != nil && catalogAudio(r.Speech.Model) == "minimax" {
			capability = "audio.minimax-hd"
		}
	}
	track, ok := g.billingTracks[capability]
	if !ok {
		return nil
	}
	for _, c := range []Channel{track.Subscription, track.Paygo} {
		if !channelValid(c) || channelFingerprint(c) != fingerprint {
			continue
		}
		copy := *g
		copy.billingTracks = nil
		copy.billingPrimaries = nil
		switch capability {
		case "video.generate":
			copy.Video = c
		case "audio.tts":
			copy.Speech = c
		case "audio.minimax-hd":
			copy.AudioMinimax = c
		}
		return &copy
	}
	return nil
}
