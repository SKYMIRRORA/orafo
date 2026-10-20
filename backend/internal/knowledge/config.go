package knowledge

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// The dev supervisor freezes its child environment when it starts. This single
// non-secret local setting lets a replacement API read explicit local consent
// without restarting the website or reloading any provider credentials.
// Production and test profiles continue to require the environment opt-in.
func tunnelDNSOptIn() bool {
	return tunnelDNSSetting(os.Getenv("ORAFO_PROFILE"), os.Getenv("ORAFO_KNOWLEDGE_ALLOW_TUNNEL_DNS"), filepath.Join("..", ".local", "knowledge-runtime.json"))
}

func tunnelDNSSetting(profile, explicit, configPath string) bool {
	if explicit != "" {
		return explicit == "1"
	}
	if profile != "dev" {
		return false
	}
	file, err := os.Open(configPath)
	if err != nil {
		return false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 1025))
	if err != nil || len(raw) > 1024 {
		return false
	}
	var config struct {
		AllowTunnelDNS *bool `json:"allowTunnelDNS"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&config); err != nil || config.AllowTunnelDNS == nil {
		return false
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return false
	}
	return *config.AllowTunnelDNS
}
