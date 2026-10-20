package gateway

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const DefaultImageRequestTimeout = 8 * time.Minute
const MaxImageRequestTimeout = 10 * time.Minute

func FromEnv() *Gateway {
	return configureImageTimeout(gatewayFromEnv(), os.Getenv("ORAFO_IMAGE_REQUEST_TIMEOUT_SECONDS"))
}

// A zero value uses the bounded image default. The caller's context still owns
// any earlier Run deadline or cancellation; this is only the HTTP upper bound.
func (g *Gateway) imageRequestTimeout() (time.Duration, error) {
	if g.imageTimeoutInvalid || g.ImageRequestTimeout < 0 || g.ImageRequestTimeout > MaxImageRequestTimeout {
		return 0, imageError("IMAGE_TIMEOUT_CONFIGURATION_INVALID", "Image request timeout must be between 1 and 600 seconds.")
	}
	if g.ImageRequestTimeout == 0 {
		return DefaultImageRequestTimeout, nil
	}
	return g.ImageRequestTimeout, nil
}

func configureImageTimeout(g *Gateway, raw string) *Gateway {
	if strings.TrimSpace(raw) == "" {
		return g
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 1 || seconds > int(MaxImageRequestTimeout/time.Second) {
		g.imageTimeoutInvalid = true
		return g
	}
	g.ImageRequestTimeout = time.Duration(seconds) * time.Second
	return g
}

func (g *Gateway) requestClient(modality string) (*http.Client, error) {
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect disabled") }}
	}
	if modality != "image" {
		return client, nil
	}
	timeout, err := g.imageRequestTimeout()
	if err != nil {
		return nil, err
	}
	// Do not mutate the shared text/media client or lose its Transport, Jar,
	// TLS policy or redirect guard. In particular, do not copy its old 180s cap.
	copy := *client
	copy.Timeout = timeout
	return &copy, nil
}
