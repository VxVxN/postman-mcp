# postman-mcp

A lightweight MCP server for the Postman API in Go. An alternative to the
official `@postman/postman-mcp-server`, designed for **minimum tokens** and
**minimum network round-trips**: server-side response trimming, an in-memory
cache, and coalescing of parallel GETs.

Transport — stdio. Authorization — `X-Api-Key` (env `POSTMAN_API_KEY`).

## Build and run

```bash
go build -o postman-mcp .
POSTMAN_API_KEY=PMAK-... ./postman-mcp
```

Config for Claude Code (`~/.claude.json`):

```json
{
  "mcpServers": {
    "postman-mcp": {
      "type": "stdio",
      "command": "/absolute/path/postman-mcp",
      "env": { "POSTMAN_API_KEY": "PMAK-..." }
    }
  }
}
```

## Tools (22)

| tool | purpose |
|---|---|
| `postman_me` | current user |
| `postman_list_workspaces` / `get` / `create` / `update` / `delete` | workspaces |
| `postman_list_collections` / `get` / `create` / `update` / `delete` / `fork` | collections |
| `postman_list_environments` / `get` / `create` / `update` / `delete` | environments |
| `postman_list_monitors` / `run_monitor` | monitors |
| `postman_list_mocks` | mocks |

### The `include` parameter — server-side trimming

All `list_*` and `get_collection` accept `include` to return only the relevant
slice of the response (see `postman/client.go`):

- `list_*` — `summary` (default, only key fields) or `full`.
- `get_collection` — `structure` (folder tree + `name/method/url`, the
  default), `requests` (full request objects, without responses/examples), or
  `full`.

Trimming is done as a stream via `buger/jsonparser` — without a full
`Unmarshal/Marshal` — so it stays cheap even on large collections.

## Client architecture

`postman/client.go`:

- `http.Transport` with keep-alive, `ForceAttemptHTTP2`, and an idle connection
  pool (32/host).
- `Accept-Encoding: gzip` + transparent response decompression.
- In-memory GET cache with a 60-second TTL (`cacheLoad`/`cacheStore`).
- `singleflight.Group` coalesces concurrent identical GETs into a single
  request.
- Targeted cache invalidation after mutations (`cacheInvalidate` by URL
  fragments — e.g. `POST /collections` clears all keys containing
  `/collections`).

## Benchmarks vs `@postman/postman-mcp-server`

Measured against a real account: 22 workspace-agnostic endpoints + one typical
collection (`core service`, 112 items).

### 1. Tool-schema size (loaded into every Claude request)

| variant | tools | ~tokens in the system prompt |
|---|---|---|
| **this server** | 22 | ~1.5–2k |
| official, minimal | 37 | ~6–10k |
| official, full | 100+ | ~25–35k |

These savings apply on **every** Claude call, not just on tool invocations.

### 2. `get_collection` response size (112-item collection)

| mode | bytes | ~tokens | % of full |
|---|---|---|---|
| `full` (≡ official response) | 97,958 | ~24,500 | 100% |
| `requests` | 58,054 | ~14,500 | 59% |
| **`structure` (default)** | **13,880** | **~3,500** | **14%** |

So a single `get_collection` saves ~21k tokens compared to the official MCP.
On `list_*`, summary mode strips `createdBy/about/createdAt` and cuts the
response by ~30–50% depending on length.

### 3. Speed

| | this server | official |
|---|---|---|
| language / runtime | Go (~10 MB binary) | Node ≥ 20 |
| cold process start | ~10–30 ms | ~400–800 ms |
| keep-alive / HTTP/2 | yes | keep-alive yes, HTTP/2 — no |
| gzip | yes | not advertised |
| in-memory GET cache (60 s) | **yes** | no |
| singleflight on concurrent GETs | **yes** | no |
| pagination / cursor | no | available on some tools |

The Postman API itself has ~1.2 s RTT latency — that's the floor for both
servers. But a repeated identical GET within 60 s is served from cache in
**<1 ms** here; the official one makes a ~1.2 s network call every time.

### Bottom line

- **Tokens:** several times cheaper — on the tool schema (5–15×) and on
  responses (`get_collection` ~7×).
- **Speed:** comparable on cold calls (bottlenecked by the Postman API),
  orders of magnitude faster on repeated calls thanks to the cache.
- **Cost:** 22 tools vs 100+. No specs, flows, runs, comments, or code-gen.
  If you don't need those (the typical case), this server is a better deal;
  if you do, use the official one.
