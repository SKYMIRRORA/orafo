package gateway

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
)

func (g *Gateway) imageEditChannel() Channel {
	if g.dedicatedImageEdit() {
		return Channel{Endpoint: g.ImageEditEndpoint, Model: g.ImageEditModel, APIKey: g.ImageEditAPIKey, AllowHTTP: g.ImageEditAllowHTTP}
	}
	c := g.Image
	c.Endpoint = g.ImageEditEndpoint
	if c.Endpoint == "" && strings.HasSuffix(g.Image.Endpoint, "/generations") {
		c.Endpoint = strings.TrimSuffix(g.Image.Endpoint, "/generations") + "/edits"
	}
	return c
}
func (g *Gateway) generateEdit(ctx context.Context, r Request) (Result, error) {
	if g.dedicatedImageEdit() {
		return g.generateSeedreamEdit(ctx, r)
	}
	channel := g.imageEditChannel()
	var payload bytes.Buffer
	form := multipart.NewWriter(&payload)
	parts := []struct {
		name, filename string
		data           []byte
	}{{"image[]", "source.png", r.ImageEdit.SourcePNG}, {"mask", "mask.png", r.ImageEdit.ProviderMaskPNG}}
	for _, part := range parts {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, part.name, part.filename))
		h.Set("Content-Type", "image/png")
		writer, err := form.CreatePart(h)
		if err != nil {
			return Result{}, err
		}
		if _, err = writer.Write(part.data); err != nil {
			return Result{}, err
		}
	}
	var prompt []string
	for _, message := range r.Messages {
		prompt = append(prompt, message.Content)
	}
	fields := []struct{ key, value string }{{"model", channel.Model}, {"prompt", strings.Join(prompt, "\n\n")}, {"n", "1"}, {"size", fmt.Sprintf("%dx%d", r.ImageEdit.Width, r.ImageEdit.Height)}, {"output_format", "png"}}
	if g.ImageResponseFormat == "b64_json" {
		fields = append(fields, struct{ key, value string }{"response_format", "b64_json"})
	}
	for _, field := range fields {
		if err := form.WriteField(field.key, field.value); err != nil {
			return Result{}, err
		}
	}
	if err := form.Close(); err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, channel.Endpoint, bytes.NewReader(payload.Bytes()))
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "Invalid image edit endpoint", "not_dispatched", false}
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+channel.APIKey)
	req.Header.Set("X-Client-Request-Id", r.OperationID)
	return g.send(ctx, r, req)
}
