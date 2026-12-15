package dotclone

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Kinds of API error, for errors.Is:
//
//	if errors.Is(err, dotclone.ErrInsufficientCredits) { ... }
var (
	ErrBadRequest          = errors.New("dotclone: bad request")           // 400 / 422: a parameter is missing or invalid
	ErrAuthentication      = errors.New("dotclone: authentication failed") // the API key is missing, wrong or revoked
	ErrInsufficientCredits = errors.New("dotclone: insufficient credits")  // 402: not enough credit
	ErrPermissionDenied    = errors.New("dotclone: permission denied")     // 403: the key may not do this
	ErrNotFound            = errors.New("dotclone: not found")             // 404
	ErrConflict            = errors.New("dotclone: conflict")              // 409
	ErrRateLimit           = errors.New("dotclone: rate limited")          // 429
	ErrServer              = errors.New("dotclone: server error")          // 5xx
)

// APIError is returned when the API answers with an error status. Use
// errors.As to read it, and errors.Is with the Err... values to check its kind.
type APIError struct {
	StatusCode int
	// Message is the API's own error text when it sent one.
	Message string
	// Body is the raw reply.
	Body   []byte
	Header http.Header
	kind   error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("dotclone: %s (HTTP %d)", e.Message, e.StatusCode)
}

// Is reports whether the error is of the given kind (ErrNotFound, ...).
func (e *APIError) Is(target error) bool { return e.kind != nil && target == e.kind }

// RequestID is the X-Request-Id of the reply, for support.
func (e *APIError) RequestID() string { return e.Header.Get("X-Request-Id") }

// RetryAfter is how long the API asked to wait (429), when it said.
func (e *APIError) RetryAfter() (seconds float64, ok bool) { return retryAfter(e.Header) }

// JSON decodes the error body (for example per-field errors) into v.
func (e *APIError) JSON(v any) error { return json.Unmarshal(e.Body, v) }

// ConnectionError means no reply came back (network down, DNS, TLS, timeout).
type ConnectionError struct {
	Timeout bool
	Err     error
}

func (e *ConnectionError) Error() string {
	if e.Timeout {
		return "dotclone: the request to the Dotclone API timed out"
	}
	return "dotclone: could not connect to the Dotclone API: " + e.Err.Error()
}

func (e *ConnectionError) Unwrap() error { return e.Err }

var kindByStatus = map[int]error{
	400: ErrBadRequest,
	401: ErrAuthentication,
	402: ErrInsufficientCredits,
	403: ErrPermissionDenied,
	404: ErrNotFound,
	409: ErrConflict,
	422: ErrBadRequest,
	429: ErrRateLimit,
}

func newAPIError(status int, body []byte, header http.Header, message string) *APIError {
	if message == "" {
		message = messageFrom(body, status)
	}
	kind := kindByStatus[status]
	if kind == nil && status >= 500 {
		kind = ErrServer
	}
	// The API currently answers a wrong / revoked key with 403 instead of 401.
	if status == 403 && isKeyProblem(message) {
		kind = ErrAuthentication
	}
	if header == nil {
		header = http.Header{}
	}
	return &APIError{StatusCode: status, Message: message, Body: body, Header: header, kind: kind}
}

func messageFrom(body []byte, status int) string {
	var obj map[string]any
	if json.Unmarshal(body, &obj) == nil && obj != nil {
		for _, key := range []string{"error", "detail", "message"} {
			switch v := obj[key].(type) {
			case string:
				if v != "" {
					return v
				}
			case map[string]any:
				if m, ok := v["message"].(string); ok && m != "" {
					return m
				}
			}
		}
		// serializer errors: {"field": ["msg", ...]}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			list, ok := obj[k].([]any)
			if !ok || len(list) == 0 {
				continue
			}
			texts := make([]string, 0, len(list))
			for _, x := range list {
				s, ok := x.(string)
				if !ok {
					texts = nil
					break
				}
				texts = append(texts, s)
			}
			if texts != nil {
				parts = append(parts, k+": "+strings.Join(texts, " "))
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "; ")
		}
	}
	t := strings.TrimSpace(string(body))
	if t != "" && len(t) < 300 && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "{") {
		return t
	}
	return fmt.Sprintf("Dotclone API returned HTTP %d.", status)
}

func isKeyProblem(message string) bool {
	m := strings.ToLower(message)
	if strings.Contains(m, "api key") {
		for _, w := range []string{"invalid", "revoked", "disabled", "expired"} {
			if strings.Contains(m, w) {
				return true
			}
		}
	}
	return strings.Contains(m, "authentication credentials were not provided") || strings.Contains(m, "account is disabled")
}

func retryAfter(h http.Header) (float64, bool) {
	v := h.Get("Retry-After")
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return max(0, n), true
}
