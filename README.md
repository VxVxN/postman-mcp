# postman-mcp

[![CI](https://github.com/VxVxN/postman-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/VxVxN/postman-mcp/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/VxVxN/postman-mcp?display_name=tag&sort=semver)](https://github.com/VxVxN/postman-mcp/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/VxVxN/postman-mcp.svg)](https://pkg.go.dev/github.com/VxVxN/postman-mcp)
[![Go Report Card](https://goreportcard.com/badge/github.com/VxVxN/postman-mcp)](https://goreportcard.com/report/github.com/VxVxN/postman-mcp)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A lightweight [MCP](https://modelcontextprotocol.io/) server for the Postman
API, written in Go. A drop-in alternative to the official
`@postman/postman-mcp-server`, optimized for **minimum tokens** and
**minimum network round-trips**: server-side response trimming, an in-memory
cache, and singleflight coalescing of parallel GETs.

- **Transport:** stdio
- **Auth:** `X-Api-Key` from the `POSTMAN_API_KEY` environment variable
- **Tools:** 22 (workspaces, collections, environments, monitors, mocks)
- **Binary size:** ~10 MB, single static file, no runtime deps

---

## Quick start

### Option 1 — prebuilt binary (no Go required)

Grab the archive for your OS/arch from the
[latest release](https://github.com/VxVxN/postman-mcp/releases/latest), unpack
it, and move `postman-mcp` somewhere on your `PATH`.

```bash
# Linux / macOS one-liner (replace VERSION + OS + ARCH)
curl -L https://github.com/VxVxN/postman-mcp/releases/latest/download/postman-mcp_Linux_x86_64.tar.gz \
  | tar -xz -C /usr/local/bin postman-mcp
```

### Option 2 — `go install`

```bash
go install github.com/VxVxN/postman-mcp@latest
```

The binary lands in `$(go env GOBIN)` (or `$(go env GOPATH)/bin`).

### Option 3 — build from source

```bash
git clone https://github.com/VxVxN/postman-mcp.git
cd postman-mcp
go build -o postman-mcp .
```

### Get a Postman API key

Generate one at <https://postman.co/settings/me/api-keys> — it looks like
`PMAK-...`.

---

## Configure your MCP client

Wherever the snippet below says `/absolute/path/postman-mcp`, use the full
path to the binary (e.g. `/usr/local/bin/postman-mcp` or
`$HOME/go/bin/postman-mcp`).

<details open>
<summary><b>Claude Code</b> (<code>~/.claude.json</code>)</summary>

```json
{
  "mcpServers": {
    "postman": {
      "type": "stdio",
      "command": "/absolute/path/postman-mcp",
      "env": { "POSTMAN_API_KEY": "PMAK-..." }
    }
  }
}
```

Or via the CLI:

```bash
claude mcp add postman /absolute/path/postman-mcp --env POSTMAN_API_KEY=PMAK-...
```
</details>

<details>
<summary><b>Claude Desktop</b> (<code>claude_desktop_config.json</code>)</summary>

```json
{
  "mcpServers": {
    "postman": {
      "command": "/absolute/path/postman-mcp",
      "env": { "POSTMAN_API_KEY": "PMAK-..." }
    }
  }
}
```

Locations:
- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`
</details>

<details>
<summary><b>Cursor</b> (<code>~/.cursor/mcp.json</code>)</summary>

```json
{
  "mcpServers": {
    "postman": {
      "command": "/absolute/path/postman-mcp",
      "env": { "POSTMAN_API_KEY": "PMAK-..." }
    }
  }
}
```
</details>

<details>
<summary><b>Any other MCP client</b></summary>

The server speaks plain MCP over stdio. Point your client at the binary and
set `POSTMAN_API_KEY` in its env. There are no flags.
</details>

Restart the client — the `postman_*` tools should appear in its tool list.

---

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

All `list_*` and `get_collection` accept `include` to return only the
relevant slice of the response (see [`postman/client.go`](postman/client.go)):

- `list_*` — `summary` (default, only key fields) or `full`.
- `get_collection` — `structure` (folder tree + `name/method/url`, the
  default), `requests` (full request objects, without responses/examples), or
  `full`.

Trimming is done as a stream via [`buger/jsonparser`](https://github.com/buger/jsonparser)
— without a full `Unmarshal`/`Marshal` — so it stays cheap even on large
collections.

### Pagination

All `list_*` tools accept optional `cursor` and `limit` parameters that map
to Postman's cursor pagination. When the API returns a `meta.nextCursor`,
it's preserved in the trimmed response — pass it back on the next call to
fetch the following page.

```jsonc
// First page
{ "tool": "postman_list_collections", "args": { "limit": 50 } }
// → { "collections": [...], "meta": { "nextCursor": "abc..." } }

// Next page
{ "tool": "postman_list_collections", "args": { "limit": 50, "cursor": "abc..." } }
```

---

## Client architecture

[`postman/client.go`](postman/client.go):

- `http.Transport` with keep-alive, `ForceAttemptHTTP2`, and an idle
  connection pool (32/host).
- `Accept-Encoding: gzip` + transparent response decompression.
- In-memory GET cache with a 60-second TTL (`cacheLoad`/`cacheStore`).
- `singleflight.Group` coalesces concurrent identical GETs into a single
  request.
- Targeted cache invalidation after mutations (`cacheInvalidate` by URL
  fragments — e.g. `POST /collections` clears all keys containing
  `/collections`).

---

## Benchmarks vs `@postman/postman-mcp-server`

Measured against a real account: 22 workspace-agnostic endpoints + one
typical collection (`core service`, 112 items).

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
| pagination / cursor | **yes** (`cursor` + `limit`) | available on some tools |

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

---

## Troubleshooting

**`POSTMAN_API_KEY is not set`** — the server exits immediately if the env
var is missing. Make sure the MCP client config passes it through `env`.

**Tools don't show up in the client** — restart the client after editing its
config; some clients cache the tool list. Check the client's MCP logs for a
stderr line from `postman-mcp`.

**`401 Unauthorized`** — bad or revoked API key. Generate a new one at
<https://postman.co/settings/me/api-keys>.

---

## Contributing

Issues and PRs welcome. To run locally:

```bash
go build -o postman-mcp .
POSTMAN_API_KEY=PMAK-... ./postman-mcp   # speaks MCP on stdin/stdout
```

## License

[MIT](LICENSE) © Vladimir Shumov
