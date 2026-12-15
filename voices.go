package dotclone

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var errEmptyID = errors.New("dotclone: an id is required")

// VoicesService manages your voices, including cloned ones.
type VoicesService struct{ c *Client }

// File is a recording to upload.
type File struct {
	Name string
	Data []byte
}

// FileFromPath reads a recording from disk.
func FileFromPath(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("dotclone: %w", err)
	}
	return File{Name: filepath.Base(path), Data: data}, nil
}

// VoiceCloneParams are the fields for [VoicesService.Clone].
type VoiceCloneParams struct {
	Name string
	// Provider is elevenlabs or minimax.
	Provider    string
	Files       []File // one or more recordings (MP3, WAV, M4A, OGG)
	Description string
	Language    string
	Gender      string
	Tags        []string
}

// List your voices. Filters: provider, include_inactive.
func (s *VoicesService) List(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/voices", query(filters), nil)
}

// Clone a voice from one or more recordings. Needs a plan with voice cloning
// and uses a voice slot.
func (s *VoicesService) Clone(ctx context.Context, p VoiceCloneParams) (Object, error) {
	if len(p.Files) == 0 {
		return nil, errors.New("dotclone: Files needs at least one recording")
	}
	fields := [][2]string{{"name", p.Name}, {"provider", p.Provider}, {"description", p.Description},
		{"language", p.Language}, {"gender", p.Gender}, {"tags", strings.Join(p.Tags, ",")}}
	body, err := buildMultipart(fields, "audio_files", p.Files)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/voices/clone", nil, body)
}

// Delete a voice.
func (s *VoicesService) Delete(ctx context.Context, voiceID string) (Object, error) {
	id, err := seg(voiceID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodDelete, "/v1/voices/"+id, nil, nil)
}

// Preview plays a sample of a voice (voice_id, provider, language).
func (s *VoicesService) Preview(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/agent/voices/preview", nil, bodyOrNil(fields))
}

// CloneProviders lists the providers that can clone voices.
func (s *VoicesService) CloneProviders(ctx context.Context) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/agent/voices/clone-providers", nil, nil)
}

var mimeTypes = map[string]string{
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4",
	".ogg": "audio/ogg", ".webm": "audio/webm", ".flac": "audio/flac",
}

// buildMultipart repeats every file under the same field name, as the API expects.
func buildMultipart(fields [][2]string, fileField string, files []File) (*multipartBody, error) {
	rb := make([]byte, 12)
	if _, err := rand.Read(rb); err != nil {
		return nil, err
	}
	boundary := "----dotclone" + hex.EncodeToString(rb)
	clean := strings.NewReplacer(`"`, "%22", "\r", "", "\n", "")
	var b bytes.Buffer
	for _, f := range fields {
		if f[1] == "" {
			continue
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n", boundary, clean.Replace(f[0]), f[1])
	}
	for i, f := range files {
		name := f.Name
		if name == "" {
			name = fmt.Sprintf("sample%d.mp3", i+1)
		}
		mime := mimeTypes[strings.ToLower(filepath.Ext(name))]
		if mime == "" {
			mime = "application/octet-stream"
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=\"%s\"; filename=\"%s\"\r\nContent-Type: %s\r\n\r\n",
			boundary, clean.Replace(fileField), clean.Replace(name), mime)
		b.Write(f.Data)
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return &multipartBody{contentType: "multipart/form-data; boundary=" + boundary, data: b.Bytes()}, nil
}
