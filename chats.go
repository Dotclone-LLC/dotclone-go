package dotclone

import (
	"context"
	"iter"
	"net/http"
)

// ChatsService runs text chats with an agent.
type ChatsService struct{ c *Client }

// Start a chat session with a published agent. fields may hold the visitor's
// details (customer_name, ...). The reply includes session_id.
func (s *ChatsService) Start(ctx context.Context, workflowID string, fields Params) (Object, error) {
	if workflowID == "" {
		return nil, errEmptyID
	}
	body, err := merge(nil, fields)
	if err != nil {
		return nil, err
	}
	body["workflow_id"] = workflowID
	return s.c.object(ctx, http.MethodPost, "/v1/chats/start", nil, body)
}

// SendMessage sends the user's message and returns the agent's reply. Uses credit.
func (s *ChatsService) SendMessage(ctx context.Context, sessionID, message string) (Object, error) {
	id, err := seg(sessionID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/chats/"+id+"/message", nil, map[string]any{"message": message})
}

// Get a chat with its messages.
func (s *ChatsService) Get(ctx context.Context, sessionID string) (Object, error) {
	id, err := seg(sessionID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodGet, "/v1/chats/"+id, nil, nil)
}

// End a chat. fields may hold a "reason".
func (s *ChatsService) End(ctx context.Context, sessionID string, fields Params) (Object, error) {
	id, err := seg(sessionID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/chats/"+id+"/end", nil, bodyOrNil(fields))
}

// List returns one page of chats.
func (s *ChatsService) List(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/chats", query(filters), nil)
}

// ListAll walks every matching chat.
func (s *ChatsService) ListAll(ctx context.Context, filters Params) iter.Seq2[Object, error] {
	return listAll(ctx, filters, "results", s.List)
}

// Stats returns totals. Filters: date_range, date_from, date_to.
func (s *ChatsService) Stats(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/chats/stats", query(filters), nil)
}
