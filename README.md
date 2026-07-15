# mem0-client-go

[![Go Reference](https://pkg.go.dev/badge/github.com/myui/mem0-client-go.svg)](https://pkg.go.dev/github.com/myui/mem0-client-go)
[![Go Version](https://img.shields.io/github/go-mod/go-version/myui/mem0-client-go)](go.mod)
[![Go Report Card](https://goreportcard.com/badge/github.com/myui/mem0-client-go)](https://goreportcard.com/report/github.com/myui/mem0-client-go)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![CI status](https://github.com/myui/mem0-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/myui/mem0-client-go/actions)

Go client for the [mem0 self-hosted server](https://github.com/mem0ai/mem0#self-hosted-server).

A minimum Go client for the [mem0](https://github.com/mem0ai/mem0) self-hosted REST API server
(FastAPI). Depends on the standard library only. The mem0 cloud (Platform API) is not supported.

## Prerequisite: run the mem0 self-hosted server

Start the server stack with the docker-compose bundled in the mem0 repository:

```bash
git clone https://github.com/mem0ai/mem0.git && cd mem0/server
cp .env.example .env   # requires LLM settings (e.g. OPENAI_API_KEY) for fact extraction
docker compose up -d   # listens on http://localhost:8888 by default (OpenAPI docs: /docs)
```

## Install

```bash
go get github.com/myui/mem0-client-go
```

## Usage

```go
import mem0 "github.com/myui/mem0-client-go"

client := mem0.New(mem0.Config{
    BaseURL: "http://localhost:8888",
    // APIKey: "...",  // only when auth is enabled on the server
})

// Simplest: store a single note verbatim (no LLM extraction, no metadata).
results, err := client.AddMemories(ctx,
    []mem0.Message{{Role: "user", Content: "Prefers Friday afternoon demos"}},
    mem0.Scope{UserID: "user-alice"}, nil, false)

// Pass a conversation and the LLM extracts facts (infer=true). Synchronous API.
results, err = client.AddMemories(ctx,
    []mem0.Message{
        {Role: "user", Content: "I'm vegetarian and allergic to nuts"},
        {Role: "assistant", Content: "Noted — no meat, no nuts"},
    },
    mem0.Scope{UserID: "user-alice"},      // scope (see below)
    map[string]any{"topic": "food"},       // metadata (optional)
    true,                                  // infer: false stores verbatim
)

// Semantic search
hits, err := client.Search(ctx, "What are the food preferences?", mem0.Scope{UserID: "user-alice"}, nil)

// Get / list / update / delete
m, err := client.GetMemory(ctx, id)
all, err := client.List(ctx, mem0.Scope{UserID: "user-alice"})
err = client.UpdateMemory(ctx, id, &newText, map[string]any{"topic": "diet"})
err = client.DeleteMemory(ctx, id)
err = client.DeleteAll(ctx, mem0.Scope{UserID: "user-alice"})
```

## Scope

Memories are scoped by any combination of three IDs (at least one required);
the server matches all given IDs. This mirrors
[mem0's scoping model](https://docs.mem0.ai/api-reference/memory/add-memories)
(`app_id` is Platform-only and does not exist on the self-hosted server):

| Level | ID | Typical use |
|---|---|---|
| User | `UserID` | user preferences, history, profile |
| Session | `RunID` | context within one conversation session |
| Agent | `AgentID` | agent-specific knowledge and settings |

```go
scope := mem0.Scope{UserID: "user-alice", AgentID: "sales-agent", RunID: "session-42"}
```

## API surface

Maps 1:1 to the self-hosted server endpoints (no version prefix; add is synchronous):

| Method | Endpoint |
|---|---|
| `AddMemories` | `POST /memories` |
| `Search` | `POST /search` |
| `List` | `GET /memories?user_id=&agent_id=&run_id=` |
| `GetMemory` | `GET /memories/{id}` |
| `UpdateMemory` | `PUT /memories/{id}` (text / metadata) |
| `DeleteMemory` | `DELETE /memories/{id}` |
| `DeleteAll` | `DELETE /memories?user_id=&agent_id=&run_id=` |

Errors: 404 maps to `mem0.ErrNotFound` (check with `errors.Is`); other 4xx/5xx map to
`*mem0.HTTPError`. Response bodies are never included in errors (they may contain memory
content).

## Tests

```bash
go test ./...                      # unit tests (httptest, no server needed)
go test -tags=integration ./...    # integration tests against a local mem0 server
```

Integration tests assume the self-hosted server is running on
`http://localhost:8888` (override with `MEM0_BASE_URL`; set `MEM0_API_KEY` if
auth is enabled). They skip automatically when the server is unreachable.
Adds use `infer=false` so no LLM is involved, except the search test which
requires the server's embedder.
