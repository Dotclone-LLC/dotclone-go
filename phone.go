package dotclone

import (
	"context"
	"net/http"
)

// PhoneNumbersService manages your phone numbers.
type PhoneNumbersService struct{ c *Client }

// List your numbers.
func (s *PhoneNumbersService) List(ctx context.Context) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/phone-numbers", nil, nil)
}

// Get one number.
func (s *PhoneNumbersService) Get(ctx context.Context, phoneNumberID string) (Object, error) {
	return s.call(ctx, http.MethodGet, phoneNumberID, "", nil)
}

// Update attaches an agent (workflow_id) or renames the number (friendly_name).
func (s *PhoneNumbersService) Update(ctx context.Context, phoneNumberID string, fields Params) (Object, error) {
	return s.call(ctx, http.MethodPatch, phoneNumberID, "", bodyOrNil(fields))
}

// Delete releases the number.
func (s *PhoneNumbersService) Delete(ctx context.Context, phoneNumberID string) (Object, error) {
	return s.call(ctx, http.MethodDelete, phoneNumberID, "", nil)
}

// GetForwarding reads the call forwarding settings.
func (s *PhoneNumbersService) GetForwarding(ctx context.Context, phoneNumberID string) (Object, error) {
	return s.call(ctx, http.MethodGet, phoneNumberID, "/forwarding", nil)
}

// SetForwarding changes the call forwarding settings.
func (s *PhoneNumbersService) SetForwarding(ctx context.Context, phoneNumberID string, fields Params) (Object, error) {
	return s.call(ctx, http.MethodPut, phoneNumberID, "/forwarding", bodyOrNil(fields))
}

// CreateSipTrunk connects a number from your own SIP provider.
func (s *PhoneNumbersService) CreateSipTrunk(ctx context.Context, fields Params) (Object, error) {
	return s.c.object(ctx, http.MethodPost, "/v1/phone-numbers/sip-trunk", nil, bodyOrNil(fields))
}

func (s *PhoneNumbersService) call(ctx context.Context, method, phoneNumberID, suffix string, body any) (Object, error) {
	id, err := seg(phoneNumberID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, method, "/v1/phone-numbers/"+id+suffix, nil, body)
}

// PhoneProvidersService lists the providers you can bring numbers from.
type PhoneProvidersService struct{ c *Client }

// List the providers.
func (s *PhoneProvidersService) List(ctx context.Context) (Object, error) {
	return s.c.object(ctx, http.MethodGet, "/v1/phone-providers", nil, nil)
}

// Get one provider (for example "twilio").
func (s *PhoneProvidersService) Get(ctx context.Context, provider string) (Object, error) {
	id, err := seg(provider)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodGet, "/v1/phone-providers/"+id, nil, nil)
}
