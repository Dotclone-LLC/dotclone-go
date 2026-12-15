package dotclone

import (
	"context"
	"net/http"
)

// AgentsService manages voice and chat agents (the API calls them workflows).
type AgentsService struct{ c *Client }

// List your agents. Filters: agent_type, workflow_type.
func (s *AgentsService) List(ctx context.Context, filters Params) ([]Object, error) {
	o, err := s.c.object(ctx, http.MethodGet, "/v1/agents", query(filters), nil)
	if err != nil {
		return nil, err
	}
	if list := o.List("data"); list != nil {
		return list, nil // the API answers with a plain list
	}
	return o.List("agents"), nil
}

// Get one agent.
func (s *AgentsService) Get(ctx context.Context, agentID string) (Object, error) {
	id, err := seg(agentID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodGet, "/v1/agents/"+id, nil, nil)
}

// Create an agent. Fields as in the API reference (name, agent_type, prompt, ...).
func (s *AgentsService) Create(ctx context.Context, fields Params) (Object, error) {
	body, err := merge(nil, fields)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/agents", nil, body)
}

// Update an agent. Pass only the fields to change.
func (s *AgentsService) Update(ctx context.Context, agentID string, fields Params) (Object, error) {
	id, err := seg(agentID)
	if err != nil {
		return nil, err
	}
	body, err := merge(nil, fields)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPut, "/v1/agents/"+id, nil, body)
}

// Delete an agent.
func (s *AgentsService) Delete(ctx context.Context, agentID string) (Object, error) {
	id, err := seg(agentID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodDelete, "/v1/agents/"+id, nil, nil)
}

// Publish an agent so it can take calls and chats. fields may be nil.
func (s *AgentsService) Publish(ctx context.Context, agentID string, fields Params) (Object, error) {
	id, err := seg(agentID)
	if err != nil {
		return nil, err
	}
	return s.c.object(ctx, http.MethodPost, "/v1/agents/"+id+"/publish", nil, bodyOrNil(fields))
}

// bodyOrNil sends no body at all when there are no fields.
func bodyOrNil(p Params) any {
	m, _ := merge(nil, p)
	if len(m) == 0 {
		return nil
	}
	return m
}
