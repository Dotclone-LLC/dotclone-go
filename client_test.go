package dotclone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// seen is what the fake API received.
type seen struct {
	Method, Path, RawQuery, Auth, UserAgent, ContentType string
	Body                                                 []byte
}

func fakeAPI(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, s seen)) (*httptest.Server, *[]seen) {
	t.Helper()
	var (
		mu  sync.Mutex
		log []seen
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s := seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("User-Agent"), r.Header.Get("Content-Type"), body}
		mu.Lock()
		log = append(log, s)
		mu.Unlock()
		handler(w, r, s)
	}))
	t.Cleanup(srv.Close)
	return srv, &log
}

func jsonReply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func echo(w http.ResponseWriter, _ *http.Request, s seen) {
	jsonReply(w, 200, map[string]any{"method": s.Method, "path": s.Path, "query": s.RawQuery, "body": string(s.Body)})
}

func newTest(t *testing.T, url string, opts ...Option) *Client {
	t.Helper()
	c, err := NewClient(append([]Option{WithAPIKey("sk_test_123"), WithBaseURL(url)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

var ctx = context.Background()

func TestNeedsKey(t *testing.T) {
	t.Setenv("DOTCLONE_API_KEY", "")
	if _, err := NewClient(); err == nil || !strings.Contains(err.Error(), "DOTCLONE_API_KEY") {
		t.Fatalf("got %v", err)
	}
}

func TestReadsEnv(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	t.Setenv("DOTCLONE_API_KEY", "sk_env_1")
	t.Setenv("DOTCLONE_BASE_URL", srv.URL+"/")
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Agents.List(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := (*log)[0].Auth; got != "Bearer sk_env_1" {
		t.Fatalf("auth %q", got)
	}
}

func TestRefusesPublicKeyAndBadURL(t *testing.T) {
	if _, err := NewClient(WithAPIKey("pk_live_x")); err == nil || !strings.Contains(err.Error(), "public key") {
		t.Fatalf("got %v", err)
	}
	if _, err := NewClient(WithAPIKey("sk_x"), WithBaseURL("ftp://x")); err == nil {
		t.Fatal("ftp accepted")
	}
	t.Setenv("DOTCLONE_BASE_URL", "")
	c, _ := NewClient(WithAPIKey("sk_x"))
	if c.BaseURL() != DefaultBaseURL {
		t.Fatal(c.BaseURL())
	}
}

func TestKeyNeverPrinted(t *testing.T) {
	c, _ := NewClient(WithAPIKey("sk_secret_999"), WithBaseURL("https://x.test"))
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v", c, c, c)} {
		if strings.Contains(s, "sk_secret_999") {
			t.Fatal("key shown:", s)
		}
	}
}

func TestCreateCallBody(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	when := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	res, err := newTest(t, srv.URL).Calls.Create(ctx, CallCreateParams{
		WorkflowID: "wf_1", ToNumber: "+14155551234", ScheduledAt: &when, Extra: Params{"variables": map[string]any{"name": "Ana"}, "skip": nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := (*log)[0]
	if s.Method != "POST" || s.Path != "/v1/calls/create" || s.Auth != "Bearer sk_test_123" || s.ContentType != "application/json" {
		t.Fatalf("%+v", s)
	}
	if !strings.HasPrefix(s.UserAgent, "dotclone-go/"+Version) {
		t.Fatal(s.UserAgent)
	}
	var got map[string]any
	_ = json.Unmarshal(s.Body, &got)
	want := `map[scheduled_at:2026-12-20T09:30:00Z to_number:+14155551234 variables:map[name:Ana] workflow_id:wf_1]`
	if fmt.Sprint(got) != want {
		t.Fatalf("body %v", got)
	}
	if res.String("path") != "/v1/calls/create" {
		t.Fatal(res)
	}
}

func TestQueryAndEscaping(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	c := newTest(t, srv.URL)
	_, _ = c.Voices.List(ctx, Params{"provider": "elevenlabs", "include_inactive": true, "empty": "", "none": nil})
	_, _ = c.Calls.Get(ctx, "a/b c")
	if q := (*log)[0].RawQuery; q != "include_inactive=true&provider=elevenlabs" {
		t.Fatal(q)
	}
	if p := (*log)[1].Path; p != "/v1/calls/a/b c" {
		// r.URL.Path is decoded; check the raw path instead
		t.Fatal(p)
	}
	if _, err := c.Agents.Get(ctx, ""); !errors.Is(err, errEmptyID) {
		t.Fatal(err)
	}
}

func TestRawPathEscaped(t *testing.T) {
	var raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw = r.URL.EscapedPath()
		jsonReply(w, 200, map[string]any{})
	}))
	defer srv.Close()
	_, _ = newTest(t, srv.URL).Calls.Get(ctx, "a/b c")
	if raw != "/v1/calls/a%2Fb%20c" {
		t.Fatal(raw)
	}
}

func TestEveryEndpoint(t *testing.T) {
	srv, _ := fakeAPI(t, echo)
	c := newTest(t, srv.URL)
	type tc struct {
		want string
		fn   func() (Object, error)
	}
	cases := []tc{
		{"GET /v1/agents/a1", func() (Object, error) { return c.Agents.Get(ctx, "a1") }},
		{"POST /v1/agents", func() (Object, error) { return c.Agents.Create(ctx, Params{"name": "x"}) }},
		{"PUT /v1/agents/a1", func() (Object, error) { return c.Agents.Update(ctx, "a1", Params{"name": "y"}) }},
		{"DELETE /v1/agents/a1", func() (Object, error) { return c.Agents.Delete(ctx, "a1") }},
		{"POST /v1/agents/a1/publish", func() (Object, error) { return c.Agents.Publish(ctx, "a1", nil) }},
		{"GET /v1/calls", func() (Object, error) { return c.Calls.List(ctx, nil) }},
		{"POST /v1/calls/c1/end", func() (Object, error) { return c.Calls.End(ctx, "c1", nil) }},
		{"DELETE /v1/calls/c1", func() (Object, error) { return c.Calls.Delete(ctx, "c1") }},
		{"GET /v1/calls/stats", func() (Object, error) { return c.Calls.Stats(ctx, Params{"date_range": "today"}) }},
		{"GET /v1/calls/campaigns", func() (Object, error) { return c.Calls.Campaigns.List(ctx, nil) }},
		{"GET /v1/calls/campaigns/k", func() (Object, error) { return c.Calls.Campaigns.Get(ctx, "k") }},
		{"POST /v1/calls/campaigns", func() (Object, error) {
			return c.Calls.Campaigns.Create(ctx, CampaignCreateParams{Name: "n", WorkflowID: "w", PhoneNumbers: Numbers("+1")})
		}},
		{"PATCH /v1/calls/campaigns/k", func() (Object, error) { return c.Calls.Campaigns.Update(ctx, "k", Params{"name": "m"}) }},
		{"DELETE /v1/calls/campaigns/k", func() (Object, error) { return c.Calls.Campaigns.Delete(ctx, "k") }},
		{"POST /v1/calls/campaigns/k/start", func() (Object, error) { return c.Calls.Campaigns.Start(ctx, "k") }},
		{"POST /v1/calls/campaigns/k/pause", func() (Object, error) { return c.Calls.Campaigns.Pause(ctx, "k") }},
		{"POST /v1/calls/campaigns/k/cancel", func() (Object, error) { return c.Calls.Campaigns.Cancel(ctx, "k", Params{"reason": "r"}) }},
		{"POST /v1/chats/start", func() (Object, error) { return c.Chats.Start(ctx, "w", Params{"customer_name": "Ana"}) }},
		{"POST /v1/chats/s1/message", func() (Object, error) { return c.Chats.SendMessage(ctx, "s1", "Hi") }},
		{"GET /v1/chats/s1", func() (Object, error) { return c.Chats.Get(ctx, "s1") }},
		{"POST /v1/chats/s1/end", func() (Object, error) { return c.Chats.End(ctx, "s1", nil) }},
		{"GET /v1/chats", func() (Object, error) { return c.Chats.List(ctx, nil) }},
		{"GET /v1/chats/stats", func() (Object, error) { return c.Chats.Stats(ctx, nil) }},
		{"GET /v1/phone-numbers", func() (Object, error) { return c.PhoneNumbers.List(ctx) }},
		{"GET /v1/phone-numbers/p1", func() (Object, error) { return c.PhoneNumbers.Get(ctx, "p1") }},
		{"PATCH /v1/phone-numbers/p1", func() (Object, error) { return c.PhoneNumbers.Update(ctx, "p1", Params{"workflow_id": "w"}) }},
		{"DELETE /v1/phone-numbers/p1", func() (Object, error) { return c.PhoneNumbers.Delete(ctx, "p1") }},
		{"GET /v1/phone-numbers/p1/forwarding", func() (Object, error) { return c.PhoneNumbers.GetForwarding(ctx, "p1") }},
		{"PUT /v1/phone-numbers/p1/forwarding", func() (Object, error) { return c.PhoneNumbers.SetForwarding(ctx, "p1", Params{"enabled": true}) }},
		{"POST /v1/phone-numbers/sip-trunk", func() (Object, error) { return c.PhoneNumbers.CreateSipTrunk(ctx, Params{"phone_number": "+1"}) }},
		{"GET /v1/phone-providers", func() (Object, error) { return c.PhoneProviders.List(ctx) }},
		{"GET /v1/phone-providers/twilio", func() (Object, error) { return c.PhoneProviders.Get(ctx, "twilio") }},
		{"POST /v1/tts/generate", func() (Object, error) { return c.TTS.Generate(ctx, TTSGenerateParams{Text: "t", VoiceID: "v"}) }},
		{"POST /v1/tts/multi-voice", func() (Object, error) { return c.TTS.MultiVoice(ctx, Params{"segments": []any{}}) }},
		{"POST /v1/tts/preview", func() (Object, error) { return c.TTS.Preview(ctx, Params{"voice_id": "v"}) }},
		{"POST /v1/tts/enhance", func() (Object, error) { return c.TTS.Enhance(ctx, Params{"text": "t"}) }},
		{"GET /v1/tts/status/42", func() (Object, error) { return c.TTS.Status(ctx, 42) }},
		{"GET /v1/tts/voices", func() (Object, error) { return c.TTS.Voices(ctx, nil) }},
		{"GET /v1/tts/providers", func() (Object, error) { return c.TTS.Providers(ctx) }},
		{"GET /v1/tts/model-settings/eleven_v3", func() (Object, error) { return c.TTS.ModelSettings(ctx, "eleven_v3") }},
		{"GET /v1/tts/user-settings", func() (Object, error) { return c.TTS.UserSettings(ctx) }},
		{"POST /v1/tts/user-settings", func() (Object, error) { return c.TTS.UpdateUserSettings(ctx, Params{"speed": 1.1}) }},
		{"DELETE /v1/voices/v1", func() (Object, error) { return c.Voices.Delete(ctx, "v1") }},
		{"POST /v1/agent/voices/preview", func() (Object, error) { return c.Voices.Preview(ctx, Params{"voice_id": "v"}) }},
		{"GET /v1/agent/voices/clone-providers", func() (Object, error) { return c.Voices.CloneProviders(ctx) }},
	}
	for _, k := range cases {
		res, err := k.fn()
		if err != nil {
			t.Fatalf("%s: %v", k.want, err)
		}
		if got := res.String("method") + " " + res.String("path"); got != k.want {
			t.Errorf("want %s, got %s", k.want, got)
		}
	}
}

func TestAgentsList(t *testing.T) {
	srv, log := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, _ seen) {
		jsonReply(w, 200, []any{map[string]any{"id": "a1"}, map[string]any{"id": "a2"}})
	})
	list, err := newTest(t, srv.URL).Agents.List(ctx, Params{"agent_type": "voice"})
	if err != nil || len(list) != 2 || list[1].String("id") != "a2" || (*log)[0].Path != "/v1/agents" || (*log)[0].RawQuery != "agent_type=voice" {
		t.Fatal(list, err)
	}
}

func TestNoBodyWhenNoFields(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	_, _ = newTest(t, srv.URL).Calls.Campaigns.Start(ctx, "k")
	if len((*log)[0].Body) != 0 || (*log)[0].ContentType != "" {
		t.Fatalf("%+v", (*log)[0])
	}
}

func TestListAll(t *testing.T) {
	srv, log := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, _ seen) {
		page := r.URL.Query().Get("page")
		var results []any
		if page <= "3" {
			results = []any{map[string]any{"id": "c" + page + "a"}, map[string]any{"id": "c" + page + "b"}}
		}
		jsonReply(w, 200, map[string]any{"results": results, "total_pages": 3})
	})
	var ids []string
	for call, err := range newTest(t, srv.URL).Calls.ListAll(ctx, Params{"status": "completed", "page_size": 2}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, call.String("id"))
	}
	if strings.Join(ids, ",") != "c1a,c1b,c2a,c2b,c3a,c3b" {
		t.Fatal(ids)
	}
	if q := (*log)[1].RawQuery; q != "page=2&page_size=2&status=completed" {
		t.Fatal(q)
	}
	// stopping early fetches no more pages
	n := len(*log)
	for range newTest(t, srv.URL).Calls.ListAll(ctx, nil) {
		break
	}
	if len(*log) != n+1 {
		t.Fatal("fetched more than one page")
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		status int
		body   any
		kind   error
		msg    string
	}{
		{400, map[string]any{"to_number": []any{"Enter a valid phone number."}, "workflow_id": []any{"This field is required."}}, ErrBadRequest,
			"to_number: Enter a valid phone number.; workflow_id: This field is required."},
		{402, map[string]any{"error": map[string]any{"message": "Not enough credit."}}, ErrInsufficientCredits, "Not enough credit."},
		{403, map[string]any{"detail": "Invalid API key."}, ErrAuthentication, "Invalid API key."},
		{403, map[string]any{"detail": "Your plan does not include voice cloning."}, ErrPermissionDenied, "Your plan does not include voice cloning."},
		{404, map[string]any{"detail": "Not found."}, ErrNotFound, "Not found."},
		{409, map[string]any{"message": "Busy."}, ErrConflict, "Busy."},
		{429, map[string]any{"detail": "Slow down."}, ErrRateLimit, "Slow down."},
	}
	for _, k := range cases {
		srv, _ := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, _ seen) {
			w.Header().Set("X-Request-Id", "req_9")
			w.Header().Set("Retry-After", "7")
			jsonReply(w, k.status, k.body)
		})
		_, err := newTest(t, srv.URL, WithMaxRetries(0)).Calls.Create(ctx, CallCreateParams{WorkflowID: "w", ToNumber: "x"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || !errors.Is(err, k.kind) || apiErr.Message != k.msg || apiErr.StatusCode != k.status {
			t.Fatalf("%d: %v", k.status, err)
		}
		if apiErr.RequestID() != "req_9" {
			t.Fatal(apiErr.RequestID())
		}
		if s, ok := apiErr.RetryAfter(); !ok || s != 7 {
			t.Fatal(s, ok)
		}
	}
}

func TestHTMLErrorAndEmptyReply(t *testing.T) {
	srv, _ := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, _ seen) {
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(502)
		_, _ = io.WriteString(w, "<html>Bad gateway</html>")
	})
	c := newTest(t, srv.URL, WithMaxRetries(0))
	_, err := c.Agents.List(ctx, nil)
	if !errors.Is(err, ErrServer) || !strings.Contains(err.Error(), "returned HTTP 502") {
		t.Fatal(err)
	}
	res, err := c.Agents.Delete(ctx, "a1")
	if err != nil || len(res) != 0 {
		t.Fatal(res, err)
	}
}

func TestConnectionAndTimeout(t *testing.T) {
	c := newTest(t, "http://127.0.0.1:1", WithMaxRetries(0))
	var ce *ConnectionError
	if _, err := c.Agents.List(ctx, nil); !errors.As(err, &ce) || ce.Timeout {
		t.Fatal(err)
	}
	srv, _ := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, s seen) {
		time.Sleep(500 * time.Millisecond)
		echo(w, r, s)
	})
	c = newTest(t, srv.URL, WithMaxRetries(0), WithTimeout(100*time.Millisecond))
	if _, err := c.Agents.List(ctx, nil); !errors.As(err, &ce) || !ce.Timeout {
		t.Fatal(err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Agents.List(cctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNoRedirects(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	srv, _ := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, _ seen) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	})
	_, err := newTest(t, srv.URL).Agents.List(ctx, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 302 || !strings.Contains(err.Error(), "/steal") || hits.Load() != 0 {
		t.Fatal(err, hits.Load())
	}
}

func TestRetries(t *testing.T) {
	var n atomic.Int32
	srv, _ := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, s seen) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			jsonReply(w, 429, map[string]any{"detail": "Slow down."})
			return
		}
		echo(w, r, s)
	})
	var waits []time.Duration
	c := newTest(t, srv.URL)
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	if _, err := c.Calls.Create(ctx, CallCreateParams{WorkflowID: "w", ToNumber: "+1"}); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 2 || len(waits) != 1 || waits[0] != 0 {
		t.Fatal(n.Load(), waits)
	}

	var down atomic.Int32
	srv2, _ := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, _ seen) {
		down.Add(1)
		jsonReply(w, 503, map[string]any{"detail": "Down."})
	})
	c2 := newTest(t, srv2.URL)
	if _, err := c2.Agents.List(ctx, nil); !errors.Is(err, ErrServer) || down.Load() != 3 {
		t.Fatal("GET retries", err, down.Load())
	}
	down.Store(0)
	if _, err := c2.Calls.Create(ctx, CallCreateParams{WorkflowID: "w", ToNumber: "+1"}); !errors.Is(err, ErrServer) || down.Load() != 1 {
		t.Fatal("POST must not be retried on 503", down.Load())
	}
}

func TestVoiceClone(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	dir := t.TempDir()
	p := filepath.Join(dir, "one.mp3")
	_ = os.WriteFile(p, []byte("MP3DATA1"), 0o600)
	f1, err := FileFromPath(p)
	if err != nil {
		t.Fatal(err)
	}
	_, err = newTest(t, srv.URL).Voices.Clone(ctx, VoiceCloneParams{
		Name: "My voice", Provider: "elevenlabs", Tags: []string{"warm", "calm"},
		Files: []File{f1, {Name: "two.wav", Data: []byte("WAVDATA2")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := (*log)[0]
	raw := string(s.Body)
	if !strings.HasPrefix(s.ContentType, "multipart/form-data; boundary=") || strings.Count(raw, `name="audio_files"`) != 2 ||
		!strings.Contains(raw, "filename=\"one.mp3\"\r\nContent-Type: audio/mpeg\r\n\r\nMP3DATA1") ||
		!strings.Contains(raw, "filename=\"two.wav\"\r\nContent-Type: audio/wav\r\n\r\nWAVDATA2") ||
		!strings.Contains(raw, "name=\"tags\"\r\n\r\nwarm,calm") || strings.Contains(raw, `name="description"`) {
		t.Fatal(raw)
	}
	// The real multipart parser sees both files under one name.
	req, _ := http.NewRequest("POST", "/", strings.NewReader(raw))
	req.Header.Set("Content-Type", s.ContentType)
	if err := req.ParseMultipartForm(1 << 20); err != nil || len(req.MultipartForm.File["audio_files"]) != 2 {
		t.Fatal(err)
	}
	if _, err := newTest(t, srv.URL).Voices.Clone(ctx, VoiceCloneParams{Name: "x"}); err == nil {
		t.Fatal("no files accepted")
	}
	if _, err := FileFromPath(filepath.Join(dir, "nope.mp3")); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestDownload(t *testing.T) {
	audio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/file.mp3", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "ID3-fake|"+r.Header.Get("Authorization"))
	}))
	defer audio.Close()
	c := newTest(t, "https://api.test")
	path := filepath.Join(t.TempDir(), "out.mp3")
	if err := c.TTS.DownloadFile(ctx, Object{"audio_url": audio.URL + "/moved"}, path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "ID3-fake|" {
		t.Fatalf("%q (the key must not be sent)", data)
	}
	if _, err := c.TTS.Download(ctx, Object{"status": "done"}); err == nil {
		t.Fatal("no URL accepted")
	}
	if _, err := c.TTS.DownloadURL(ctx, "file:///etc/passwd"); err == nil {
		t.Fatal("file URL accepted")
	}
}

func TestObjectGetters(t *testing.T) {
	o, _ := decodeObject([]byte(`{"id":"c1","duration":42,"cost":0.25,"done":true,"agent":{"name":"A"},"results":[{"id":"x"}],"big":12345678901234}`))
	if o.String("id") != "c1" || o.Int("duration") != 42 || o.Float("cost") != 0.25 || !o.Bool("done") ||
		o.Object("agent").String("name") != "A" || o.List("results")[0].String("id") != "x" || o.Int("big") != 12345678901234 ||
		o.String("duration") != "42" || o.String("missing") != "" {
		t.Fatal(o)
	}
	var v struct {
		ID       string `json:"id"`
		Duration int    `json:"duration"`
	}
	if err := o.Decode(&v); err != nil || v.ID != "c1" || v.Duration != 42 {
		t.Fatal(v, err)
	}
	arr, _ := decodeObject([]byte(`[1,2]`))
	if arr["data"] == nil {
		t.Fatal(arr)
	}
}

func TestRawRequest(t *testing.T) {
	srv, log := fakeAPI(t, echo)
	var out map[string]any
	if err := newTest(t, srv.URL).Request(ctx, "GET", "v1/something", map[string][]string{"a": {"1"}}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if (*log)[0].Path != "/v1/something" || (*log)[0].RawQuery != "a=1" || out["path"] != "/v1/something" {
		t.Fatal(*log, out)
	}
}

func TestConcurrentUse(t *testing.T) {
	srv, _ := fakeAPI(t, echo)
	_ = srv
	c := newTest(t, srv.URL)
	done := make(chan error, 20)
	for i := 0; i < 20; i++ {
		go func() { _, err := c.Calls.Stats(ctx, nil); done <- err }()
	}
	for i := 0; i < 20; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
