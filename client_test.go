package mem0_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	mem0 "github.com/myui/mem0-client-go"
)

type captured struct {
	method, path, auth string
	body               map[string]any
}

func capture(t *testing.T, got *[]captured, respond func(path string) any) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := captured{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&c.body)
		*got = append(*got, c)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(respond(r.URL.Path))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAddWireFormat(t *testing.T) {
	var got []captured
	server := capture(t, &got, func(path string) any {
		if path == "/memories" {
			return map[string]any{"results": []any{map[string]any{"id": "m-1", "memory": "fact", "event": "ADD"}}}
		}
		return map[string]any{}
	})
	client := mem0.New(mem0.Config{BaseURL: server.URL})

	results, err := client.AddMemories(context.Background(),
		[]mem0.Message{{Role: "user", Content: "fact"}},
		mem0.Scope{UserID: "t=t1/u=u1", AgentID: "agent-1", RunID: "run-1"},
		map[string]any{"k": "v"}, false)
	if err != nil {
		t.Fatalf("AddMemories: %v", err)
	}
	if len(results) != 1 || results[0].Event != "ADD" {
		t.Errorf("results = %+v", results)
	}
	add := got[0]
	if add.path != "/memories" || add.body["user_id"] != "t=t1/u=u1" {
		t.Errorf("add = %+v", add)
	}
	if add.body["agent_id"] != "agent-1" || add.body["run_id"] != "run-1" {
		t.Errorf("agent/run = %v/%v", add.body["agent_id"], add.body["run_id"])
	}
	// infer=false must be sent explicitly (server default is true).
	if add.body["infer"] != false {
		t.Errorf("infer = %v, want false", add.body["infer"])
	}
	// No API key configured: no auth header.
	if add.auth != "" {
		t.Errorf("auth = %q, want empty", add.auth)
	}
}

func TestAPIKeyHeader(t *testing.T) {
	var got []captured
	server := capture(t, &got, func(string) any { return map[string]any{"results": []any{}} })
	client := mem0.New(mem0.Config{BaseURL: server.URL, APIKey: "secret"})

	if _, err := client.Search(context.Background(), "q", mem0.Scope{UserID: "u-1"}, nil); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if got[0].auth != "Token secret" {
		t.Errorf("auth = %q", got[0].auth)
	}
}

func TestNotFound(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	client := mem0.New(mem0.Config{BaseURL: server.URL})

	_, err := client.GetMemory(context.Background(), "missing")
	if !errors.Is(err, mem0.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestScopeValidation(t *testing.T) {
	client := mem0.New(mem0.Config{BaseURL: "http://unused"})
	if _, err := client.AddMemories(context.Background(),
		[]mem0.Message{{Role: "user", Content: "x"}}, mem0.Scope{}, nil, true); err == nil {
		t.Fatal("empty scope must be rejected")
	}
	if _, err := client.List(context.Background(), mem0.Scope{}); err == nil {
		t.Fatal("empty scope must be rejected")
	}
}
