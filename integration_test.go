//go:build integration

package mem0_test

// Integration tests against a real mem0 self-hosted server running on
// localhost (see README "Prerequisite"):
//
//	cd mem0/server && docker compose up -d
//	go test -tags=integration ./...
//
// Override the endpoint with MEM0_BASE_URL, and set MEM0_API_KEY if the
// server has auth enabled. Tests use infer=false (verbatim storage) so they
// stay deterministic and do not depend on the server's LLM configuration;
// only TestIntegrationSearch requires a working embedder.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	mem0 "github.com/myui/mem0-client-go"
)

func integrationClient(t *testing.T) (*mem0.Client, mem0.Scope) {
	t.Helper()
	baseURL := os.Getenv("MEM0_BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8888"
	}
	// Fail fast with a clear message when the server is not running.
	resp, err := http.Get(baseURL + "/docs")
	if err != nil {
		t.Skipf("mem0 server not reachable at %s (start it with `docker compose up -d` in mem0/server): %v", baseURL, err)
	}
	_ = resp.Body.Close()

	client := mem0.New(mem0.Config{BaseURL: baseURL, APIKey: os.Getenv("MEM0_API_KEY")})
	// Unique user per run: keeps runs isolated and cleanup safe.
	scope := mem0.Scope{UserID: fmt.Sprintf("mem0-client-go-it-%d", time.Now().UnixNano())}
	t.Cleanup(func() {
		_ = client.DeleteAll(context.Background(), scope)
	})
	return client, scope
}

func TestIntegrationLifecycle(t *testing.T) {
	client, scope := integrationClient(t)
	ctx := context.Background()

	// Add verbatim (no LLM involved).
	results, err := client.AddMemories(ctx,
		[]mem0.Message{
			{Role: "user", Content: "prefers Friday afternoon demos"},
			{Role: "user", Content: "annual budget is 10M yen"},
		},
		scope, map[string]any{"topic": "integration-test"}, false)
	if err != nil {
		t.Fatalf("AddMemories: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("AddMemories returned no results")
	}
	id := results[0].ID

	// Get.
	got, err := client.GetMemory(ctx, id)
	if err != nil {
		t.Fatalf("GetMemory: %v", err)
	}
	if got.UserID != scope.UserID {
		t.Errorf("user_id = %q, want %q", got.UserID, scope.UserID)
	}
	if got.Memory == "" {
		t.Error("memory content is empty")
	}

	// List sees everything we added.
	all, err := client.List(ctx, scope)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) < len(results) {
		t.Errorf("List = %d memories, want >= %d", len(all), len(results))
	}

	// Update text.
	newText := "annual budget increased to 15M yen"
	if err := client.UpdateMemory(ctx, id, &newText, nil); err != nil {
		t.Fatalf("UpdateMemory: %v", err)
	}
	got, err = client.GetMemory(ctx, id)
	if err != nil {
		t.Fatalf("GetMemory after update: %v", err)
	}
	if got.Memory != newText {
		t.Errorf("memory = %q, want %q", got.Memory, newText)
	}

	// Delete one; it must disappear.
	if err := client.DeleteMemory(ctx, id); err != nil {
		t.Fatalf("DeleteMemory: %v", err)
	}
	if _, err := client.GetMemory(ctx, id); !errors.Is(err, mem0.ErrNotFound) {
		t.Errorf("GetMemory after delete = %v, want ErrNotFound", err)
	}

	// Delete the rest in the scope; list must come back empty.
	if err := client.DeleteAll(ctx, scope); err != nil {
		t.Fatalf("DeleteAll: %v", err)
	}
	all, err = client.List(ctx, scope)
	if err != nil {
		t.Fatalf("List after wipe: %v", err)
	}
	if len(all) != 0 {
		t.Errorf("List after wipe = %d memories, want 0", len(all))
	}
}

func TestIntegrationSearch(t *testing.T) {
	client, scope := integrationClient(t)
	ctx := context.Background()

	added, err := client.AddMemories(ctx,
		[]mem0.Message{{Role: "user", Content: "the customer prefers on-premise deployment"}},
		scope, nil, false)
	if err != nil {
		t.Fatalf("AddMemories: %v", err)
	}
	if len(added) == 0 {
		t.Fatal("AddMemories returned no results")
	}

	// Requires the server's embedder; searching the memory's own words must
	// rank it in the results.
	hits, err := client.Search(ctx, "on-premise deployment preference", scope, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("Search returned no hits for the memory's own words")
	}
	found := false
	for _, h := range hits {
		if h.ID == added[0].ID {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("added memory %s not in search hits: %+v", added[0].ID, hits)
	}
}

func TestIntegrationUserIsolation(t *testing.T) {
	client, scope := integrationClient(t)
	ctx := context.Background()
	otherScope := mem0.Scope{UserID: scope.UserID + "-other"}
	t.Cleanup(func() { _ = client.DeleteAll(ctx, otherScope) })

	if _, err := client.AddMemories(ctx,
		[]mem0.Message{{Role: "user", Content: "secret of user A"}}, scope, nil, false); err != nil {
		t.Fatalf("AddMemories: %v", err)
	}
	if _, err := client.AddMemories(ctx,
		[]mem0.Message{{Role: "user", Content: "secret of user B"}}, otherScope, nil, false); err != nil {
		t.Fatalf("AddMemories(other): %v", err)
	}

	all, err := client.List(ctx, scope)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, m := range all {
		if m.UserID != scope.UserID {
			t.Errorf("memory of %q leaked into %q's list", m.UserID, scope.UserID)
		}
	}
}
