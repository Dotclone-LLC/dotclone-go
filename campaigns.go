package dotclone

import (
	"context"
	"iter"
	"net/http"
	"time"
)

// CampaignsService manages batches of outbound calls.
type CampaignsService struct{ c *Client }

// CampaignNumber is one person to call, with optional variables for the agent.
type CampaignNumber struct {
	Phone     string         `json:"phone"`
	Variables map[string]any `json:"variables,omitempty"`
}

// Numbers makes a CampaignNumber list from plain numbers.
func Numbers(phones ...string) []CampaignNumber {
	out := make([]CampaignNumber, len(phones))
	for i, p := range phones {
		out[i] = CampaignNumber{Phone: p}
	}
	return out
}

// CampaignCreateParams are the fields for [CampaignsService.Create].
type CampaignCreateParams struct {
	Name               string           `json:"name"`
	WorkflowID         string           `json:"workflow_id"`
	PhoneNumbers       []CampaignNumber `json:"phone_numbers"`
	MaxConcurrentCalls int              `json:"max_concurrent_calls,omitempty"`
	MaxDurationSeconds int              `json:"max_duration_seconds,omitempty"`
	ScheduledAt        *time.Time       `json:"scheduled_at,omitempty"`
	// Extra fields from the API reference (retry_enabled, ...).
	Extra Params `json:"-"`
}

// List returns one page of campaigns. Filters: page, page_size, status.
func (s *CampaignsService) List(ctx context.Context, filters Params) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/calls/campaigns", query(filters), nil)
}

// ListAll walks every matching campaign.
func (s *CampaignsService) ListAll(ctx context.Context, filters Params) iter.Seq2[Object, error] {
	return listAll(ctx, filters, "campaigns", s.List)
}

// Get one campaign.
func (s *CampaignsService) Get(ctx context.Context, campaignID string) (Object, error) {
	return s.call(ctx, http.MethodGet, campaignID, "", nil)
}

// Create a campaign. It does not start until you call Start.
func (s *CampaignsService) Create(ctx context.Context, p CampaignCreateParams) (Object, error) {
	body, err := merge(p, p.Extra)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/calls/campaigns", nil, body)
}

// Update a campaign that has not finished. Pass only the fields to change.
func (s *CampaignsService) Update(ctx context.Context, campaignID string, fields Params) (Object, error) {
	return s.call(ctx, http.MethodPatch, campaignID, "", bodyOrNil(fields))
}

// Delete a campaign.
func (s *CampaignsService) Delete(ctx context.Context, campaignID string) (Object, error) {
	return s.call(ctx, http.MethodDelete, campaignID, "", nil)
}

// Start calling. This places real calls and uses credit.
func (s *CampaignsService) Start(ctx context.Context, campaignID string) (Object, error) {
	return s.call(ctx, http.MethodPost, campaignID, "/start", nil)
}

// Pause a running campaign.
func (s *CampaignsService) Pause(ctx context.Context, campaignID string) (Object, error) {
	return s.call(ctx, http.MethodPost, campaignID, "/pause", nil)
}

// Cancel a campaign. fields may hold a "reason".
func (s *CampaignsService) Cancel(ctx context.Context, campaignID string, fields Params) (Object, error) {
	return s.call(ctx, http.MethodPost, campaignID, "/cancel", bodyOrNil(fields))
}

func (s *CampaignsService) call(ctx context.Context, method, campaignID, suffix string, body any) (Object, error) {
	id, err := seg(campaignID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, method, "/v1/calls/campaigns/"+id+suffix, nil, body)
}
