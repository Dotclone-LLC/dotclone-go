# Changelog

## 0.1.0 (15 Dec 2026)

First beta.

- `dotclone.NewClient` with every public endpoint: agents, calls, call campaigns, chats,
  phone numbers, phone providers, text to speech and voices, named as in the Node.js,
  Python and PHP libraries.
- Go 1.23+, standard library only. Every method takes a `context.Context`.
- Replies are `dotclone.Object` with typed getters and `Decode` into your own struct.
- `ListAll()` walks every page with `range`.
- `errors.Is(err, dotclone.ErrNotFound)` and friends; `*APIError` carries the status and body.
- Automatic retries with backoff; requests that create something are never sent twice.
- Redirects are never followed, so the key stays with the API.
- `TTS.DownloadFile()` saves generated audio (without sending the key); `Voices.Clone()`
  uploads one or more recordings.
