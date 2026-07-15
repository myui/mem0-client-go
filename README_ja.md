# mem0-client-go

[![Go Reference](https://pkg.go.dev/badge/github.com/myui/mem0-client-go.svg)](https://pkg.go.dev/github.com/myui/mem0-client-go)
[![Go Version](https://img.shields.io/github/go-mod/go-version/myui/mem0-client-go)](go.mod)
[![Go Report Card](https://goreportcard.com/badge/github.com/myui/mem0-client-go)](https://goreportcard.com/report/github.com/myui/mem0-client-go)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![CI status](https://github.com/myui/mem0-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/myui/mem0-client-go/actions)

Go client for the [mem0 self-hosted server](https://github.com/mem0ai/mem0#self-hosted-server).

[mem0](https://github.com/mem0ai/mem0) の self-hosted REST API server(FastAPI)を Go から利用するための
minimum なクライアント。標準ライブラリのみに依存する。mem0 cloud(Platform API)はサポートしない。

## 前提: mem0 self-hosted server の起動

mem0 リポジトリ同梱の docker-compose でサーバ一式を起動しておく:

```bash
git clone https://github.com/mem0ai/mem0.git && cd mem0/server
cp .env.example .env   # OPENAI_API_KEY 等、fact 抽出に使う LLM の設定が必要
docker compose up -d   # 既定で http://localhost:8888 (OpenAPI docs: /docs)
```

## インストール

```bash
go get github.com/myui/mem0-client-go
```

## 使い方

```go
import mem0 "github.com/myui/mem0-client-go"

client := mem0.New(mem0.Config{
    BaseURL: "http://localhost:8888",
    // APIKey: "...",  // サーバ側で認証を有効にした場合のみ
})

// 最小の使い方: メモを 1 件そのまま保存(LLM 抽出なし・metadata なし)。
results, err := client.AddMemories(ctx,
    []mem0.Message{{Role: "user", Content: "デモは金曜午後が好み"}},
    mem0.Scope{UserID: "user-alice"}, nil, false)

// 会話を渡すと LLM が fact を抽出して保存する(infer=true)。同期 API。
results, err = client.AddMemories(ctx,
    []mem0.Message{
        {Role: "user", Content: "私はベジタリアンでナッツアレルギーです"},
        {Role: "assistant", Content: "承知しました。肉とナッツを避けます"},
    },
    mem0.Scope{UserID: "user-alice"},      // scope(下記参照)
    map[string]any{"topic": "food"},       // metadata(任意)
    true,                                  // infer: false なら逐語保存
)

// 意味検索
hits, err := client.Search(ctx, "食事の好みは？", mem0.Scope{UserID: "user-alice"}, nil)

// 取得・列挙・更新・削除
m, err := client.GetMemory(ctx, id)
all, err := client.List(ctx, mem0.Scope{UserID: "user-alice"})
err = client.UpdateMemory(ctx, id, &newText, map[string]any{"topic": "diet"})
err = client.DeleteMemory(ctx, id)
err = client.DeleteAll(ctx, mem0.Scope{UserID: "user-alice"})
```

## Scope

memory は 3 つの ID の任意の組み合わせでスコープされる(最低 1 つ必須。指定した ID すべてに
一致するものが対象)。[mem0 の scoping model](https://docs.mem0.ai/api-reference/memory/add-memories)
に準拠(`app_id` は Platform 専用で self-hosted server には存在しない):

| レベル | ID | 用途 |
|---|---|---|
| User | `UserID` | ユーザーの好み、履歴、プロファイル |
| Session | `RunID` | 特定の会話セッション内の文脈 |
| Agent | `AgentID` | エージェント固有の知識、設定 |

```go
scope := mem0.Scope{UserID: "user-alice", AgentID: "sales-agent", RunID: "session-42"}
```

## API サーフェス

self-hosted server のエンドポイントと 1:1 に対応する(バージョン prefix なし・add は同期):

| メソッド | エンドポイント |
|---|---|
| `AddMemories` | `POST /memories` |
| `Search` | `POST /search` |
| `List` | `GET /memories?user_id=&agent_id=&run_id=` |
| `GetMemory` | `GET /memories/{id}` |
| `UpdateMemory` | `PUT /memories/{id}`(text / metadata) |
| `DeleteMemory` | `DELETE /memories/{id}` |
| `DeleteAll` | `DELETE /memories?user_id=&agent_id=&run_id=` |

エラー: 404 は `mem0.ErrNotFound`(`errors.Is` で判定)、その他の 4xx/5xx は `*mem0.HTTPError`。
レスポンス本文はエラーに含めない(記憶内容の漏洩防止)。

## テスト

```bash
go test ./...                      # ユニットテスト(httptest。サーバ不要)
go test -tags=integration ./...    # ローカルの mem0 server に対する integration test
```

integration test は self-hosted server が `http://localhost:8888` で起動している前提
(`MEM0_BASE_URL` で変更可、認証有効時は `MEM0_API_KEY` を設定)。サーバに到達できない場合は
自動で skip する。add は `infer=false` で LLM 非依存(search テストのみ embedder が必要)。
