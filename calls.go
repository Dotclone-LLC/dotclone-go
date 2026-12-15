package dotclone

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// CallsService places and reads phone calls.
type CallsService struct {
	c         *Client
	Campaigns *CampaignsService
}

// CallCreateParams are the fields for [CallsService.Create].
type CallCreateParams struct {
	// WorkflowID is the id of a published agent.
	WorkflowID string `json:"workflow_id"`
	// ToNumber in E.164 format, for example +14155551234.
	ToNumber           string     `json:"to_number"`
	MaxDurationSeconds int        `json:"max_duration_seconds,omitempty"`
	ScheduledAt        *time.Time `json:"scheduled_at,omitempty"` // call later instead of now
	// Extra fields from the API reference (variables, ...).
	Extra Params `json:"-"`
}

// Create places an outbound call with a published agent. This places a real
// call and uses credit. It is never retried after a failure that may have
// reached the server, so the call is not placed twice.
func (s *CallsService) Create(ctx context.Context, p CallCreateParams) (Object, error) {
	body, err := merge(p, p.Extra)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/calls/create", nil, body)
}

// List returns one page of calls. Filters: page, page_size (at most 100),
// status, call_type, agent_id, sentiment, date_range, date_from, date_to,
// search, ordering.
func (s *CallsService) List(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/calls", query(filters), nil)
}

// ListAll walks every matching call, fetching more pages as you loop:
//
//	for call, err := range client.Calls.ListAll(ctx, dotclone.Params{"status": "completed"}) {
//		if err != nil { return err }
//		fmt.Println(call.String("id"))
//	}
func (s *CallsService) ListAll(ctx context.Context, filters Params) iter.Seq2[Object, error] {
	return listAll(ctx, filters, "results", s.List)
}

// Get a call with its transcript, recording and cost.
func (s *CallsService) Get(ctx context.Context, callID string) (Object, error) {
	id, err := seg(callID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodGet, "/v1/calls/"+id, nil, nil)
}

// End hangs up a call that is in progress. fields may hold a "reason".
func (s *CallsService) End(ctx context.Context, callID string, fields Params) (Object, error) {
	id, err := seg(callID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/calls/"+id+"/end", nil, bodyOrNil(fields))
}

// Delete a call record.
func (s *CallsService) Delete(ctx context.Context, callID string) (Object, error) {
	id, err := seg(callID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodDelete, "/v1/calls/"+id, nil, nil)
}

// Stats returns totals. date_range defaults to last_30_days.
func (s *CallsService) Stats(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/calls/stats", query(filters), nil)
}

// listAll pages through a list method; page_size in filters is the batch size (default 100).
func listAll(ctx context.Context, filters Params, itemsKey string, list func(context.Context, Params) (Object, error)) iter.Seq2[Object, error] {
	size := 100
	if n, ok := filters["page_size"].(int); ok && n > 0 {
		size = n
	}
	return paginate(ctx, itemsKey, size, func(ctx context.Context, page int) (Object, error) {
		p := Params{}
		for k, v := range filters {
			p[k] = v
		}
		p["page"] = page
		p["page_size"] = size
		return list(ctx, p)
	})
}
