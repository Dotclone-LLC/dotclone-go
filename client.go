// Package dotclone is the official Go library for the Dotclone API: AI voice
// and chat agents, phone calls, campaigns, text to speech and voice cloning.
//
//	client, err := dotclone.NewClient() // reads DOTCLONE_API_KEY
//	call, err := client.Calls.Create(ctx, dotclone.CallCreateParams{
//		WorkflowID: "YOUR_AGENT_ID",
//		ToNumber:   "+14155551234",
//	})
//
// Replies are [Object] values (the API's JSON, as in the API reference at
// https://dotclone.com/pages/api-reference/).
package dotclone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

// Version of this library.
const Version = "0.1.0"

// DefaultBaseURL is used when no base URL is set.
const DefaultBaseURL = "https://api.dotclone.com"

const (
	defaultTimeout    = 60 * time.Second
	defaultMaxRetries = 2
)

var retryStatus = []int{408, 429, 500, 502, 503, 504}

// Requests that are safe to send twice. A POST (create a call, start a chat,
// generate speech) is only retried when the server says "too many requests",
// because a repeat could place a second call or charge twice.
var idempotent = []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions}

// Client talks to the Dotclone API. Create one with [NewClient] and reuse it;
// it is safe for concurrent use.
type Client struct {
	Agents         *AgentsService
	Calls          *CallsService
	Chats          *ChatsService
	PhoneNumbers   *PhoneNumbersService
	PhoneProviders *PhoneProvidersService
	TTS            *TTSService
	Voices         *VoicesService

	apiKey     string
	baseURL    string
	timeout    time.Duration
	maxRetries int
	headers    http.Header
	http       *http.Client
	sleep      func(context.Context, time.Duration) error
}

// Option changes a setting of [NewClient].
type Option func(*Client)

// WithAPIKey sets the secret key (sk_live_...). Defaults to DOTCLONE_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = key } }

// WithBaseURL sets the API address. Defaults to DOTCLONE_BASE_URL or https://api.dotclone.com.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithTimeout sets the time limit per request attempt (default 60 s).
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithMaxRetries sets how often busy / failed requests are retried (default 2).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = max(0, n) } }

// WithHTTPClient sets your own *http.Client (proxies, tests, ...). Its
// redirect policy is replaced: the client never follows redirects, so the key
// cannot reach another host.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithHeader adds a header to every request.
func WithHeader(key, value string) Option {
	return func(c *Client) { c.headers.Set(key, value) }
}

// NewClient makes a client. With no options it reads DOTCLONE_API_KEY (and
// DOTCLONE_BASE_URL when set).
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		apiKey:     os.Getenv("DOTCLONE_API_KEY"),
		baseURL:    os.Getenv("DOTCLONE_BASE_URL"),
		timeout:    defaultTimeout,
		maxRetries: defaultMaxRetries,
		headers:    http.Header{},
		sleep:      sleepCtx,
	}
	for _, o := range opts {
		o(c)
	}
	if c.apiKey == "" {
		return nil, errors.New("dotclone: no API key. Use WithAPIKey(\"sk_live_...\") or set the DOTCLONE_API_KEY " +
			"environment variable. Create a key in the Dotclone app under API Keys")
	}
	if strings.HasPrefix(c.apiKey, "pk_") {
		return nil, errors.New("dotclone: this is a public key (pk_...). Server SDK calls need the secret key (sk_live_...)")
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if u, err := url.Parse(c.baseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("dotclone: base URL %q must start with https://", c.baseURL)
	}
	hc := &http.Client{}
	if c.http != nil {
		copied := *c.http
		hc = &copied
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.http = hc
	if c.headers.Get("User-Agent") == "" {
		c.headers.Set("User-Agent", "dotclone-go/"+Version+" "+runtime.Version())
	}
	c.headers.Set("Accept", "application/json")

	c.Agents = &AgentsService{c}
	c.Calls = &CallsService{c: c, Campaigns: &CampaignsService{c}}
	c.Chats = &ChatsService{c}
	c.PhoneNumbers = &PhoneNumbersService{c}
	c.PhoneProviders = &PhoneProvidersService{c}
	c.TTS = &TTSService{c}
	c.Voices = &VoicesService{c}
	return c, nil
}

// BaseURL is the API address this client uses.
func (c *Client) BaseURL() string { return c.baseURL }

// String never shows the key.
func (c *Client) String() string { return "dotclone.Client(" + c.baseURL + ")" }

// GoString never shows the key (for %#v).
func (c *Client) GoString() string { return c.String() }

// Request calls any endpoint this library has no method for yet. body is sent
// as JSON when not nil. The reply is decoded into out when out is not nil.
func (c *Client) Request(ctx context.Context, method, path string, query url.Values, body, out any) error {
	data, err := c.do(ctx, method, "/"+strings.TrimLeft(path, "/"), query, body)
	if err != nil || out == nil || len(data) == 0 {
		return err
	}
	return json.Unmarshal(data, out)
}

type multipartBody struct {
	contentType string
	data        []byte
}

func (c *Client) object(ctx context.Context, method, path string, query url.Values, body any) (Object, error) {
	data, err := c.do(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	return decodeObject(data)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + encodeQuery(query)
	}
	var payload []byte
	contentType := ""
	switch b := body.(type) {
	case nil:
	case *multipartBody:
		payload, contentType = b.data, b.contentType
	default:
		var err error
		if payload, err = json.Marshal(b); err != nil {
			return nil, fmt.Errorf("dotclone: encode request: %w", err)
		}
		contentType = "application/json"
	}

	for attempt := 0; ; attempt++ {
		res, data, err := c.send(ctx, method, u, payload, contentType, true)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !c.shouldRetry(method, attempt, res, err) {
			if err != nil {
				return nil, err
			}
			if res.StatusCode >= 300 && res.StatusCode < 400 {
				// Following it could send the key to another host.
				to := res.Header.Get("Location")
				if to == "" {
					to = "another address"
				}
				return nil, newAPIError(res.StatusCode, data, res.Header,
					fmt.Sprintf("The API answered with a redirect to %s. Check the base URL.", to))
			}
			if res.StatusCode >= 400 {
				return nil, newAPIError(res.StatusCode, data, res.Header, "")
			}
			return data, nil
		}
		if err := c.sleep(ctx, c.delay(attempt, res)); err != nil {
			return nil, err
		}
	}
}

func (c *Client) send(ctx context.Context, method, u string, payload []byte, contentType string, withKey bool) (*http.Response, []byte, error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(actx, method, u, rd)
	if err != nil {
		return nil, nil, fmt.Errorf("dotclone: %w", err)
	}
	if withKey {
		req.Header = c.headers.Clone()
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	} else {
		req.Header.Set("User-Agent", c.headers.Get("User-Agent"))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() == nil && errors.Is(actx.Err(), context.DeadlineExceeded) {
			return nil, nil, &ConnectionError{Timeout: true, Err: err}
		}
		return nil, nil, &ConnectionError{Err: err}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		if ctx.Err() == nil && errors.Is(actx.Err(), context.DeadlineExceeded) {
			return nil, nil, &ConnectionError{Timeout: true, Err: err}
		}
		return nil, nil, &ConnectionError{Err: err}
	}
	return res, data, nil
}

func (c *Client) shouldRetry(method string, attempt int, res *http.Response, err error) bool {
	if attempt >= c.maxRetries {
		return false
	}
	if err != nil {
		// We can't tell whether a failed POST reached the server, so only
		// requests that are safe to repeat are retried.
		return slices.Contains(idempotent, method)
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return slices.Contains(idempotent, method) && slices.Contains(retryStatus, res.StatusCode)
}

func (c *Client) delay(attempt int, res *http.Response) time.Duration {
	if res != nil {
		if wait, ok := retryAfter(res.Header); ok && wait <= 60 {
			return time.Duration(wait * float64(time.Second))
		}
	}
	base := min(8.0, 0.5*float64(int(1)<<attempt))
	return time.Duration(base * (0.75 + rand.Float64()/2) * float64(time.Second))
}

// download fetches a public file (generated audio). The API key is never sent
// to it, and redirects to the file's storage are followed.
func (c *Client) download(ctx context.Context, u string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("dotclone: %w", err)
	}
	req.Header.Set("User-Agent", c.headers.Get("User-Agent"))
	plain := *c.http
	plain.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if r.URL.Scheme != "https" && r.URL.Scheme != "http" {
			return errors.New("redirect to a non-HTTP address")
		}
		return nil
	}
	res, err := plain.Do(req)
	if err != nil {
		if ctx.Err() == nil && errors.Is(actx.Err(), context.DeadlineExceeded) {
			return nil, &ConnectionError{Timeout: true, Err: err}
		}
		return nil, &ConnectionError{Err: err}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, &ConnectionError{Err: err}
	}
	if res.StatusCode >= 400 {
		return nil, newAPIError(res.StatusCode, data, res.Header, "")
	}
	return data, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func encodeQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		for _, v := range q[k] {
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(url.QueryEscape(k))
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(v))
		}
	}
	return b.String()
}

// seg is one path segment, URL-escaped (ids never break the URL).
func seg(id string) (string, error) {
	if id == "" {
		return "", errEmptyID
	}
	return url.PathEscape(id), nil
}
