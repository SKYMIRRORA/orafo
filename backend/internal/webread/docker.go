package webread

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DockerRenderer is trusted control code. Only its fixed offline browser image
// receives public HTML. The child has no Docker socket, network or host mounts.
type DockerRenderer struct {
	Socket string
	Image  string
}

func RendererProfileDigest(image string) string {
	return Sum([]byte(Profile + "\n" + PolicyVersion + "\n" + image + "\ndocker-none-readonly-cap0-uid1000-js0-v1"))
}
func (d *DockerRenderer) Digest() string { return RendererProfileDigest(d.Image) }
func (d *DockerRenderer) http() *http.Client {
	socket := d.Socket
	if socket == "" {
		socket = "/var/run/docker.sock"
	}
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}, Timeout: 20 * time.Second}
}
func (d *DockerRenderer) call(ctx context.Context, method, path string, body any, max int) ([]byte, int, error) {
	var input io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		input = bytes.NewReader(b)
	}
	r, e := http.NewRequestWithContext(ctx, method, "http://docker/v1.45"+path, input)
	if e != nil {
		return nil, 0, e
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	response, e := d.http().Do(r)
	if e != nil {
		return nil, 0, e
	}
	defer response.Body.Close()
	b, e := io.ReadAll(io.LimitReader(response.Body, int64(max+1)))
	if e != nil || len(b) > max {
		return nil, response.StatusCode, fail("renderer_response_limit")
	}
	return b, response.StatusCode, nil
}
func containerName(operation string, index int) string {
	return fmt.Sprintf("orafo-web-read-%s-%d", operation, index)
}

type dockerInspect struct {
	ID     string `json:"Id"`
	Image  string `json:"Image"`
	Config struct {
		User   string
		Labels map[string]string
	}
	HostConfig struct {
		NetworkMode    string
		ReadonlyRootfs bool
		CapDrop        []string
	}
	State struct {
		Running  bool
		ExitCode int
		Status   string
	}
}

func (d *DockerRenderer) inspect(ctx context.Context, name, operation string) (dockerInspect, bool, error) {
	var v dockerInspect
	b, status, e := d.call(ctx, "GET", "/containers/"+url.PathEscape(name)+"/json", nil, 1<<20)
	if e != nil {
		return v, false, e
	}
	if status == 404 {
		return v, false, nil
	}
	if status != 200 || json.Unmarshal(b, &v) != nil || v.Config.Labels["orafo.webread.operation"] != operation || v.Config.Labels["orafo.owner"] != "sandbox-webread-20261021" {
		return v, false, fail("renderer_identity_mismatch")
	}
	return v, true, nil
}
func (d *DockerRenderer) Stop(ctx context.Context, id string) (bool, error) {
	if !uuidPattern.MatchString(id) {
		return false, fail("request_invalid")
	}
	for i := 0; i < MaxPages; i++ {
		v, exists, e := d.inspect(ctx, containerName(id, i), id)
		if e != nil {
			return false, e
		}
		if !exists {
			continue
		}
		if v.State.Running {
			_, status, e := d.call(ctx, "POST", "/containers/"+v.ID+"/kill?signal=SIGKILL", nil, 4096)
			if e != nil || status != 204 && status != 409 {
				return false, fail("renderer_stop_unproven")
			}
			for j := 0; j < 30; j++ {
				v, exists, e = d.inspect(ctx, containerName(id, i), id)
				if e != nil {
					return false, e
				}
				if !exists || !v.State.Running {
					break
				}
				select {
				case <-ctx.Done():
					return false, ctx.Err()
				case <-time.After(50 * time.Millisecond):
				}
			}
		}
		if v.State.Running {
			return false, fail("renderer_stop_unproven")
		}
		if exists {
			_, status, e := d.call(ctx, "DELETE", "/containers/"+v.ID, nil, 4096)
			if e != nil || status != 204 && status != 404 {
				return false, fail("renderer_cleanup_failed")
			}
		}
	}
	return true, nil
}
func (d *DockerRenderer) Render(ctx context.Context, id string, index int, html []byte) (Rendered, Receipt, error) {
	var out Rendered
	proof := Receipt{Kind: "docker-offline-chromium-v1", ImageDigest: d.Image}
	if !uuidPattern.MatchString(id) || index < 0 || index >= MaxPages || len(html) > MaxHTMLBytes || !strings.HasPrefix(d.Image, "sha256:") || len(d.Image) != 71 {
		return out, proof, fail("renderer_configuration_invalid")
	}
	name := containerName(id, index)
	if _, exists, e := d.inspect(ctx, name, id); e != nil || exists {
		return out, proof, fail("renderer_original_requires_reconcile")
	}
	encoded := base64.StdEncoding.EncodeToString(html)
	chunks := (len(encoded) + 7999) / 8000
	env := []string{fmt.Sprintf("ORAFO_WEB_CHUNKS=%d", chunks), "HOME=/tmp", "TMPDIR=/tmp"}
	for i := 0; i < chunks; i++ {
		end := (i + 1) * 8000
		if end > len(encoded) {
			end = len(encoded)
		}
		env = append(env, fmt.Sprintf("ORAFO_WEB_%d=%s", i, encoded[i*8000:end]))
	}
	body := map[string]any{"Image": d.Image, "User": "1000:1000", "Env": env, "Labels": map[string]string{"orafo.owner": "sandbox-webread-20261021", "orafo.webread.operation": id}, "HostConfig": map[string]any{"NetworkMode": "none", "ReadonlyRootfs": true, "Memory": int64(768 << 20), "MemorySwap": int64(768 << 20), "NanoCpus": int64(1e9), "PidsLimit": int64(128), "CapDrop": []string{"ALL"}, "SecurityOpt": []string{"no-new-privileges"}, "Tmpfs": map[string]string{"/tmp": "rw,nosuid,nodev,size=134217728,mode=1777"}, "LogConfig": map[string]any{"Type": "json-file", "Config": map[string]string{"max-size": "8m", "max-file": "1"}}}}
	b, status, e := d.call(ctx, "POST", "/containers/create?name="+name, body, 1<<20)
	if e != nil || status != 201 {
		return out, proof, fail("renderer_create_failed")
	}
	var created struct {
		ID string `json:"Id"`
	}
	if json.Unmarshal(b, &created) != nil || created.ID == "" {
		return out, proof, fail("renderer_create_failed")
	}
	proof.ContainerID = created.ID
	// Cleanup checks immutable labels before any destructive request.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = d.Stop(cleanup, id)
	}()
	_, status, e = d.call(ctx, "POST", "/containers/"+created.ID+"/start", nil, 4096)
	if e != nil || status != 204 {
		return out, proof, fail("renderer_start_failed")
	}
	for {
		v, exists, e := d.inspect(ctx, name, id)
		if e != nil || !exists {
			return out, proof, fail("renderer_receipt_missing")
		}
		if !v.State.Running {
			if v.Image != d.Image {
				return out, proof, fail("renderer_image_mismatch")
			}
			proof.NetworkMode = v.HostConfig.NetworkMode
			proof.ReadOnlyRoot = v.HostConfig.ReadonlyRootfs
			proof.User = v.Config.User
			for _, cap := range v.HostConfig.CapDrop {
				if cap == "ALL" {
					proof.CapDropAll = true
				}
			}
			proof.ExitCode = v.State.ExitCode
			proof.TerminationProven = true
			break
		}
		select {
		case <-ctx.Done():
			return out, proof, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if proof.ExitCode != 0 || proof.NetworkMode != "none" || !proof.ReadOnlyRoot || !proof.CapDropAll || proof.User != "1000:1000" {
		return out, proof, fail("renderer_failed")
	}
	logs, status, e := d.call(ctx, "GET", "/containers/"+created.ID+"/logs?stdout=1&stderr=1", nil, 6<<20)
	if e != nil || status != 200 {
		return out, proof, fail("renderer_logs_unavailable")
	}
	var stdout bytes.Buffer
	for len(logs) > 0 {
		if len(logs) < 8 {
			return out, proof, fail("renderer_logs_invalid")
		}
		n := int(binary.BigEndian.Uint32(logs[4:8]))
		if n < 0 || n > len(logs)-8 {
			return out, proof, fail("renderer_logs_invalid")
		}
		if logs[0] == 1 {
			stdout.Write(logs[8 : 8+n])
		}
		logs = logs[8+n:]
	}
	dec := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil || dec.Decode(&struct{}{}) != io.EOF || out.JavascriptEnabled || len(out.DOM) < 1 || len(out.DOM) > 2<<20 || len(out.Text) > MaxTextBytes || len(out.Title) > 2048 || len(out.PNG) == 0 || len(out.PNG) > MaxPNGBytes || out.TextDroppedBytes < 0 {
		return out, proof, fail("renderer_output_invalid")
	}
	proof.JavascriptEnabled = out.JavascriptEnabled
	proof.SubresourceRequests = out.SubresourceRequests
	return out, proof, nil
}
