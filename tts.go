package dotclone

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
)

// TTSService turns text into speech.
type TTSService struct{ c *Client }

// TTSGenerateParams are the fields for [TTSService.Generate].
type TTSGenerateParams struct {
	Text     string `json:"text"`
	VoiceID  string `json:"voice_id"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	// Settings such as speed, stability, similarity_boost (see TTS.ModelSettings).
	Settings Params `json:"settings,omitempty"`
	Extra    Params `json:"-"`
}

// Generate turns text into speech. Uses credit. The reply includes audio_url;
// fetch it with Download.
func (s *TTSService) Generate(ctx context.Context, p TTSGenerateParams) (Object, error) {
	body, err := merge(p, p.Extra)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/tts/generate", nil, body)
}

// MultiVoice makes one audio file from several voices (segments). Uses credit.
func (s *TTSService) MultiVoice(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/tts/multi-voice", nil, bodyOrNil(fields))
}

// Preview makes a short sample of a voice (voice_id, provider, model, text, settings).
func (s *TTSService) Preview(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/tts/preview", nil, bodyOrNil(fields))
}

// Enhance adds pauses and emotion tags so the text sounds more natural.
func (s *TTSService) Enhance(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/tts/enhance", nil, bodyOrNil(fields))
}

// Status of a speech job.
func (s *TTSService) Status(ctx context.Context, ttsID int64) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/tts/status/"+strconv.FormatInt(ttsID, 10), nil, nil)
}

// Voices lists the voices. Filters: provider, model.
func (s *TTSService) Voices(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/tts/voices", query(filters), nil)
}

// Providers lists the speech providers and models.
func (s *TTSService) Providers(ctx context.Context) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/tts/providers", nil, nil)
}

// ModelSettings says which settings (speed, stability, ...) a model supports, with their ranges.
func (s *TTSService) ModelSettings(ctx context.Context, modelID string) (Object, error) {
	id, err := seg(modelID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodGet, "/v1/tts/model-settings/"+id, nil, nil)
}

// UserSettings reads your default voice and model.
func (s *TTSService) UserSettings(ctx context.Context) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/tts/user-settings", nil, nil)
}

// UpdateUserSettings changes your default voice and model.
func (s *TTSService) UpdateUserSettings(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/tts/user-settings", nil, bodyOrNil(fields))
}

// Download fetches generated audio. result is a reply from Generate,
// MultiVoice or Preview. The API key is never sent with this download.
func (s *TTSService) Download(ctx context.Context, result Object) ([]byte, error) {
	for _, k := range []string{"audio_url", "preview_url", "url"} {
		if u := result.String(k); u != "" {
			return s.DownloadURL(ctx, u)
		}
	}
	return nil, errors.New("dotclone: no audio URL found in this result")
}

// DownloadURL fetches audio from an address.
func (s *TTSService) DownloadURL(ctx context.Context, audioURL string) ([]byte, error) {
	u, err := url.Parse(audioURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, errors.New("dotclone: the audio URL must start with http:// or https://")
	}
	return s.c.download(ctx, audioURL)
}

// DownloadFile saves generated audio to path.
func (s *TTSService) DownloadFile(ctx context.Context, result Object, path string) error {
	data, err := s.Download(ctx, result)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
