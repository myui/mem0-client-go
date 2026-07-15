// Package mem0 is a standalone Go client for the mem0 self-hosted REST
// server (https://github.com/mem0ai/mem0#self-hosted-server). Minimum
// implementation with no dependencies beyond the standard library.
package mem0

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// ErrNotFound is returned for 404 responses.
var ErrNotFound = errors.New("mem0: not found")

// HTTPError is a non-2xx (non-404) response.
type HTTPError struct {
	Status int
	Method string
	Path   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("mem0: %s %s returned %d", e.Method, e.Path, e.Status)
}

// Memory is the wire shape of a mem0 memory.
type Memory struct {
	ID         string         `json:"id"`
	Memory     string         `json:"memory"`
	UserID     string         `json:"user_id,omitempty"`
	AgentID    string         `json:"agent_id,omitempty"`
	RunID      string         `json:"run_id,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Categories []string       `json:"categories,omitempty"`
	Score      float64        `json:"score,omitempty"`
	CreatedAt  string         `json:"created_at,omitempty"`
	UpdatedAt  string         `json:"updated_at,omitempty"`
}

// Message is one conversation turn for Add.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Scope identifies whose memories are accessed. At least one ID must be set.
//
//	Level   | ID      | Typical use
//	--------|---------|------------------------------------------
//	User    | UserID  | user preferences, history, profile
//	Session | RunID   | context within one conversation session
//	Agent   | AgentID | agent-specific knowledge and settings
//
// IDs can be combined (e.g. UserID+AgentID) and the server matches all of
// the given IDs. This mirrors mem0's scoping model
// (https://docs.mem0.ai/api-reference/memory/add-memories); app_id is
// Platform-only and does not exist on the self-hosted server.
type Scope struct {
	UserID  string
	AgentID string
	RunID   string
}

func (s Scope) validate() error {
	if s.UserID == "" && s.AgentID == "" && s.RunID == "" {
		return errors.New("mem0: scope requires at least one of UserID / AgentID / RunID")
	}
	return nil
}

// apply sets the scope fields onto a JSON request body.
func (s Scope) apply(body map[string]any) {
	if s.UserID != "" {
		body["user_id"] = s.UserID
	}
	if s.AgentID != "" {
		body["agent_id"] = s.AgentID
	}
	if s.RunID != "" {
		body["run_id"] = s.RunID
	}
}

// query returns the scope as URL query parameters.
func (s Scope) query() url.Values {
	q := url.Values{}
	if s.UserID != "" {
		q.Set("user_id", s.UserID)
	}
	if s.AgentID != "" {
		q.Set("agent_id", s.AgentID)
	}
	if s.RunID != "" {
		q.Set("run_id", s.RunID)
	}
	return q
}

// doJSON executes a request and decodes the JSON response. Error bodies are
// not included in errors: they may contain memory content.
func doJSON(client *http.Client, req *http.Request, method, path string, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mem0: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%s %s: %w", method, path, ErrNotFound)
	case resp.StatusCode >= 400:
		return &HTTPError{Status: resp.StatusCode, Method: method, Path: path}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("mem0: decode %s %s response: %w", method, path, err)
	}
	return nil
}

// Config configures the self-hosted server client (the default deployment)
// (https://github.com/mem0ai/mem0#self-hosted-server).
type Config struct {
	// BaseURL of the self-hosted server (e.g. http://localhost:8888).
	BaseURL string
	// APIKey is sent as "Authorization: Token <key>" when set (the server's
	// verify_auth accepts requests without it when auth is not configured).
	APIKey string
	// HTTPClient defaults to http.DefaultClient.
	HTTPClient *http.Client
}

// Client talks to the mem0 self-hosted REST server (the default
// deployment). Its API differs from the Platform API: no version prefix,
// synchronous POST /memories and no app_id entity. PUT /memories/{id} can
// update text and metadata.
type Client struct {
	cfg Config
}

// New creates the self-hosted server client.
func New(cfg Config) *Client {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	return &Client{cfg: cfg}
}

// AddResult is one entry of the synchronous add response.
type AddResult struct {
	ID     string `json:"id"`
	Memory string `json:"memory"`
	Event  string `json:"event"` // ADD | UPDATE | DELETE | NONE
}

// AddMemories stores messages synchronously in the given scope.
func (c *Client) AddMemories(ctx context.Context, messages []Message, scope Scope, metadata map[string]any, infer bool) ([]AddResult, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	body := map[string]any{
		"messages": messages,
		"metadata": metadata,
	}
	scope.apply(body)
	if !infer {
		body["infer"] = false
	}
	var resp struct {
		Results []AddResult `json:"results"`
	}
	if err := c.do(ctx, http.MethodPost, "/memories", nil, body, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

// Search performs semantic search within the scope's memories.
func (c *Client) Search(ctx context.Context, query string, scope Scope, filters map[string]any) ([]Memory, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	body := map[string]any{"query": query}
	scope.apply(body)
	if len(filters) > 0 {
		body["filters"] = filters
	}
	var resp struct {
		Results []Memory `json:"results"`
	}
	if err := c.do(ctx, http.MethodPost, "/search", nil, body, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

// List returns every memory in the scope.
func (c *Client) List(ctx context.Context, scope Scope) ([]Memory, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	var resp struct {
		Results []Memory `json:"results"`
	}
	if err := c.do(ctx, http.MethodGet, "/memories", scope.query(), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

// GetMemory fetches one memory.
func (c *Client) GetMemory(ctx context.Context, id string) (*Memory, error) {
	var resp Memory
	if err := c.do(ctx, http.MethodGet, "/memories/"+url.PathEscape(id), nil, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateMemory replaces a memory's text and/or metadata.
func (c *Client) UpdateMemory(ctx context.Context, id string, text *string, metadata map[string]any) error {
	body := map[string]any{}
	if text != nil {
		body["text"] = *text
	}
	if metadata != nil {
		body["metadata"] = metadata
	}
	return c.do(ctx, http.MethodPut, "/memories/"+url.PathEscape(id), nil, body, nil)
}

// DeleteMemory deletes one memory.
func (c *Client) DeleteMemory(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/memories/"+url.PathEscape(id), nil, nil, nil)
}

// DeleteAll deletes every memory in the scope.
func (c *Client) DeleteAll(ctx context.Context, scope Scope) error {
	if err := scope.validate(); err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, "/memories", scope.query(), nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.cfg.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var reqBody = bytes.NewReader(nil)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("mem0: encode request: %w", err)
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reqBody)
	if err != nil {
		return fmt.Errorf("mem0: build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Token "+c.cfg.APIKey)
	}
	return doJSON(c.cfg.HTTPClient, req, method, path, out)
}
