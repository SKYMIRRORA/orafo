package objectstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Destructive integration actions require the exact explicitly owned resource,
// never a historical/shared container name or an implicit default.
type s3RestartExpectation struct{ ID, Owner, Environment, Volume, Endpoint string }
type s3RestartContainer struct {
	ID     string `json:"Id"`
	Config struct{ Labels map[string]string }
	State  struct {
		Running   bool
		StartedAt string
	}
	Mounts          []struct{ Type, Name, Destination string }
	NetworkSettings struct {
		Ports map[string][]struct{ HostIP, HostPort string }
	}
}
type s3RestartVolume struct {
	Name   string
	Labels map[string]string
}

func validateS3RestartTarget(e s3RestartExpectation, c s3RestartContainer, v s3RestartVolume) error {
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(e.ID) || e.Owner == "" || e.Environment == "" || e.Volume == "" || e.Endpoint == "" {
		return fmt.Errorf("explicit full container ID, owner, environment, volume and S3 endpoint are required")
	}
	if c.ID != e.ID || !c.State.Running || c.Config.Labels["orafo.test.owner"] != e.Owner || c.Config.Labels["orafo.test.id"] != e.Environment {
		return fmt.Errorf("container identity, running state or ownership mismatch")
	}
	if v.Name != e.Volume || v.Labels["orafo.test.owner"] != e.Owner || v.Labels["orafo.test.id"] != e.Environment {
		return fmt.Errorf("persistent volume identity or ownership mismatch")
	}
	persistent := false
	for _, mount := range c.Mounts {
		if mount.Destination == "/data" {
			persistent = mount.Type == "volume" && mount.Name == e.Volume
		}
	}
	if !persistent {
		return fmt.Errorf("owned persistent /data volume is required")
	}
	ports := c.NetworkSettings.Ports["8333/tcp"]
	if len(ports) != 1 || ports[0].HostIP != "127.0.0.1" || ports[0].HostPort == "" || e.Endpoint != "http://"+net.JoinHostPort("127.0.0.1", ports[0].HostPort) {
		return fmt.Errorf("S3 endpoint must match this container's exact loopback port")
	}
	return nil
}

type s3OwnedRestart struct {
	expect s3RestartExpectation
	before s3RestartContainer
}

func inspectS3Restart[T any](t *testing.T, args ...string) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		t.Fatal("owned resource inspection failed", err)
	}
	var rows []T
	if json.Unmarshal(b, &rows) != nil || len(rows) != 1 {
		t.Fatal("owned resource inspection must return exactly one object")
	}
	return rows[0]
}

func (r s3OwnedRestart) verify(t *testing.T) s3RestartContainer {
	t.Helper()
	c := inspectS3Restart[s3RestartContainer](t, "inspect", r.expect.ID)
	v := inspectS3Restart[s3RestartVolume](t, "volume", "inspect", r.expect.Volume)
	if err := validateS3RestartTarget(r.expect, c, v); err != nil {
		t.Fatal(err)
	}
	return c
}

func ownedS3RestartTarget(t *testing.T) s3OwnedRestart {
	t.Helper()
	e := s3RestartExpectation{ID: os.Getenv("ORAFO_TEST_S3_RESTART_CONTAINER_ID"), Owner: os.Getenv("ORAFO_TEST_S3_RESTART_OWNER"), Environment: os.Getenv("ORAFO_TEST_S3_RESTART_ENVIRONMENT"), Volume: os.Getenv("ORAFO_TEST_S3_RESTART_VOLUME")}
	// Reject absent identity before even inspecting Docker or creating a bucket.
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(e.ID) || e.Owner == "" || e.Environment == "" || e.Volume == "" {
		t.Fatal("explicit owned S3 restart container ID/owner/environment/volume are required")
	}
	s, err := FromEnv()
	if err != nil || s == nil {
		t.Fatal("owned restart requires explicit S3 configuration")
	}
	e.Endpoint = strings.TrimSuffix(s.Client.EndpointURL().String(), "/")
	r := s3OwnedRestart{expect: e}
	r.before = r.verify(t)
	return r
}

func (r s3OwnedRestart) restart(t *testing.T) {
	t.Helper()
	r.verify(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "restart", r.expect.ID).Run(); err != nil {
		t.Fatal("owned S3 restart failed", err)
	}
	after := r.verify(t)
	if after.State.StartedAt == r.before.State.StartedAt {
		t.Fatal("container restart did not produce a new actual start time")
	}
	b, _ := json.Marshal(map[string]any{"containerID": r.expect.ID, "owner": r.expect.Owner, "environment": r.expect.Environment, "volume": r.expect.Volume, "endpoint": r.expect.Endpoint, "beforeStartedAt": r.before.State.StartedAt, "afterStartedAt": after.State.StartedAt, "sameContainerAndOwnedVolume": true})
	t.Logf("S3_OWNED_RESTART_PROOF %s", b)
}

func TestS3RestartTargetRejectsForeignOrUnboundResources(t *testing.T) {
	e := s3RestartExpectation{ID: strings.Repeat("a", 64), Owner: "skip-owner", Environment: "own-environment", Volume: "own-volume", Endpoint: "http://127.0.0.1:18333"}
	c := s3RestartContainer{ID: e.ID}
	c.State.Running = true
	c.Config.Labels = map[string]string{"orafo.test.owner": e.Owner, "orafo.test.id": e.Environment}
	c.Mounts = append(c.Mounts, struct{ Type, Name, Destination string }{"volume", e.Volume, "/data"})
	c.NetworkSettings.Ports = map[string][]struct{ HostIP, HostPort string }{"8333/tcp": {{"127.0.0.1", "18333"}}}
	v := s3RestartVolume{Name: e.Volume, Labels: map[string]string{"orafo.test.owner": e.Owner, "orafo.test.id": e.Environment}}
	if err := validateS3RestartTarget(e, c, v); err != nil {
		t.Fatal("explicit owned target rejected", err)
	}
	for _, kind := range []string{"missing-id", "short-id", "other-id", "foreign-container-owner", "foreign-environment", "stopped", "foreign-volume-owner", "other-volume", "ephemeral-data", "public-port", "wrong-endpoint", "no-port"} {
		t.Run(kind, func(t *testing.T) {
			ec, cc, vc := e, c, v
			// JSON copies prevent mutations in one negative from changing another.
			b, _ := json.Marshal(c)
			json.Unmarshal(b, &cc)
			b, _ = json.Marshal(v)
			json.Unmarshal(b, &vc)
			switch kind {
			case "missing-id":
				ec.ID = ""
			case "short-id":
				ec.ID = "aaaa"
			case "other-id":
				cc.ID = strings.Repeat("b", 64)
			case "foreign-container-owner":
				cc.Config.Labels["orafo.test.owner"] = "foreign"
			case "foreign-environment":
				cc.Config.Labels["orafo.test.id"] = "foreign"
			case "stopped":
				cc.State.Running = false
			case "foreign-volume-owner":
				vc.Labels["orafo.test.owner"] = "foreign"
			case "other-volume":
				cc.Mounts[0].Name = "foreign"
			case "ephemeral-data":
				cc.Mounts[0].Type = "tmpfs"
			case "public-port":
				cc.NetworkSettings.Ports["8333/tcp"][0].HostIP = "0.0.0.0"
			case "wrong-endpoint":
				ec.Endpoint = "http://127.0.0.1:8333"
			case "no-port":
				delete(cc.NetworkSettings.Ports, "8333/tcp")
			}
			if validateS3RestartTarget(ec, cc, vc) == nil {
				t.Fatal("unowned or unbound destructive target accepted", kind)
			}
		})
	}
}
