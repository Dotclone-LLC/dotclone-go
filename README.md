# Dotclone Go library

The official Go library for the [Dotclone API](https://dotclone.com/pages/api-reference/):
AI voice and chat agents, phone calls, campaigns, text to speech and voice cloning.

> **Beta (0.1).** Method names follow the API reference and may still change before 1.0.

## Install

```sh
go get github.com/Dotclone-LLC/dotclone-go
```

Go 1.23 or newer. No dependencies outside the standard library.

## Quick start

Create a secret API key in the Dotclone app (**API Keys**), then:

```sh
export DOTCLONE_API_KEY="sk_live_..."
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	dotclone "github.com/Dotclone-LLC/dotclone-go"
)

func main() {
	client, err := dotclone.NewClient() // reads DOTCLONE_API_KEY
	if err != nil {
		log.Fatal(err)
	}

	// Place a call with one of your published agents
	call, err := client.Calls.Create(context.Background(), dotclone.CallCreateParams{
		WorkflowID: "YOUR_AGENT_ID",
		ToNumber:   "+14155551234",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(call.String("id"), call.String("status"))
}
```

Keep the secret key on your server. Never ship it in a mobile or desktop app.

## Replies

Every method returns a `dotclone.Object`: the API's JSON, as the
[API reference](https://dotclone.com/pages/api-reference/) shows it. Read fields with
`String`, `Int`, `Float`, `Bool`, `Object` and `List`, or copy it into your own struct:

```go
var c struct {
	ID       string `json:"id"`
	Duration int    `json:"duration"`
}
err := call.Decode(&c)
```

Optional fields are a `dotclone.Params` map with the API's own names (`date_range`,
`customer_name`, ...), so the reference and this library read the same.

## What you can do

| Area | Methods |
|---|---|
| `client.Agents` | `List`, `Get`, `Create`, `Update`, `Delete`, `Publish` |
| `client.Calls` | `Create`, `List`, `ListAll`, `Get`, `End`, `Delete`, `Stats` |
| `client.Calls.Campaigns` | `Create`, `List`, `ListAll`, `Get`, `Update`, `Start`, `Pause`, `Cancel`, `Delete` |
| `client.Chats` | `Start`, `SendMessage`, `Get`, `End`, `List`, `ListAll`, `Stats` |
| `client.PhoneNumbers` | `List`, `Get`, `Update`, `Delete`, `GetForwarding`, `SetForwarding`, `CreateSipTrunk` |
| `client.PhoneProviders` | `List`, `Get` |
| `client.TTS` | `Generate`, `MultiVoice`, `Preview`, `Enhance`, `Download`, `DownloadURL`, `DownloadFile`, `Status`, `Voices`, `Providers`, `ModelSettings`, `UserSettings`, `UpdateUserSettings` |
| `client.Voices` | `List`, `Clone`, `Delete`, `Preview`, `CloneProviders` |

For an endpoint without a method yet: `client.Request(ctx, "GET", "/v1/...", query, body, &out)`.

### Chat with an agent

```go
chat, err := client.Chats.Start(ctx, "YOUR_CHAT_AGENT_ID", dotclone.Params{"customer_name": "Ana"})
reply, err := client.Chats.SendMessage(ctx, chat.String("session_id"), "Do you have a table for two tonight?")
fmt.Println(reply.String("response"))
_, err = client.Chats.End(ctx, chat.String("session_id"), dotclone.Params{"reason": "completed"})
```

### Text to speech

```go
result, err := client.TTS.Generate(ctx, dotclone.TTSGenerateParams{
	Text:     "Hello! Thanks for calling.",
	VoiceID:  "EXAVITQu4vr4xnSDxMaL",
	Provider: "elevenlabs",
	Settings: dotclone.Params{"speed": 1.0},
})
err = client.TTS.DownloadFile(ctx, result, "hello.mp3")
```

### Every page of results

`ListAll` fetches more pages as you loop (Go 1.23 range-over-func):

```go
for call, err := range client.Calls.ListAll(ctx, dotclone.Params{"status": "completed", "date_range": "last_7_days"}) {
	if err != nil {
		return err
	}
	fmt.Println(call.String("id"))
}
```

### A campaign

```go
campaign, err := client.Calls.Campaigns.Create(ctx, dotclone.CampaignCreateParams{
	Name:         "Reminders",
	WorkflowID:   "YOUR_AGENT_ID",
	PhoneNumbers: dotclone.Numbers("+14155551234", "+14155550000"),
})
// Nothing is called until you start it:
_, err = client.Calls.Campaigns.Start(ctx, campaign.String("id"))
```

### Clone a voice

```go
f, err := dotclone.FileFromPath("sample1.mp3")
voice, err := client.Voices.Clone(ctx, dotclone.VoiceCloneParams{
	Name:     "Support voice",
	Provider: "elevenlabs",
	Files:    []dotclone.File{f, {Name: "sample2.wav", Data: wavBytes}},
})
```

## Errors

When the API answers with an error status you get an `*APIError` with `StatusCode`,
`Message` (the API's own text) and `Body`. Check its kind with `errors.Is`:

| Value | When |
|---|---|
| `ErrBadRequest` | 400 / 422: a parameter is missing or invalid |
| `ErrAuthentication` | the API key is missing, wrong or revoked |
| `ErrInsufficientCredits` | 402: not enough credit |
| `ErrPermissionDenied` | 403: the key may not do this |
| `ErrNotFound` | 404 |
| `ErrConflict` | 409 |
| `ErrRateLimit` | 429; `RetryAfter()` is the wait in seconds |
| `ErrServer` | 5xx |

No reply at all gives a `*ConnectionError` (its `Timeout` field says whether it timed out).

```go
_, err := client.Calls.Create(ctx, params)
switch {
case errors.Is(err, dotclone.ErrInsufficientCredits):
	fmt.Println("Top up your balance first.")
case errors.Is(err, dotclone.ErrNotFound):
	fmt.Println("No such agent.")
case err != nil:
	return err
}
```

## Retries, timeouts and cancelling

Busy or failed requests are retried twice with backoff. A request that creates something
(a call, a chat message, speech) is only retried on 429 "too many requests", so a call is never
placed twice. The client never follows redirects, so your key cannot be sent to another address.
Every method takes a `context.Context`; cancel it to stop a request and its retries.

```go
client, err := dotclone.NewClient(
	dotclone.WithTimeout(30*time.Second), // per attempt (default 60 s)
	dotclone.WithMaxRetries(0),           // default 2
)
```

## Options

| Option | Default |
|---|---|
| `WithAPIKey` | `DOTCLONE_API_KEY` |
| `WithBaseURL` | `DOTCLONE_BASE_URL` or `https://api.dotclone.com` |
| `WithTimeout` | 60 s |
| `WithMaxRetries` | 2 |
| `WithHTTPClient` | a new `http.Client` (pass your own for proxies) |
| `WithHeader` | none |

## Development

```sh
go test ./...   # offline tests against a local fake API (no network)
go vet ./...
```

## Licence

MIT
