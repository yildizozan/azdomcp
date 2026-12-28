# azdomcp — Azure DevOps Server (on-prem) MCP server

An [MCP](https://modelcontextprotocol.io) stdio server, written in Go, that exposes
**Azure DevOps Server (on-premises / TFS)** to AI agents over its REST API using a
**Personal Access Token (PAT)**. It surfaces:

- the **project list** in a collection,
- **build / YAML multi-stage pipelines** — definitions, runs, stages (timeline) and logs,
- **classic Release Management** — definitions, releases, stages and logs.

> This targets **Azure DevOps Server** (your own host/collection), not the cloud
> service. Microsoft's official `azure-devops-mcp` is cloud-only (Entra ID,
> `dev.azure.com`); this server speaks to `https://{host}[/tfs]/{collection}` with a PAT.

## Build

```sh
go build -o bin/azdomcp ./cmd/azdomcp
```

Requires Go 1.26+. The only dependency is `github.com/mark3labs/mcp-go`.

### Docker

A multi-stage `Dockerfile` builds a static binary and runs it on a minimal
**Chainguard Wolfi** base (unprivileged uid 65532, CA roots included). The image
defaults to the HTTP transport on `:8080`:

```sh
docker build -t azdomcp .
docker run --rm -p 8080:8080 \
  -e AZDO_SERVER_URL=https://devops.yildizozan.com \
  -e AZDO_COLLECTION=DefaultCollection \
  -e AZDO_PAT=<token> \
  azdomcp
# -> http://localhost:8080/mcp
```

Provide the PAT via `-e`/secret at runtime — never bake it into the image
(`.env` is excluded by `.dockerignore`).

### Kubernetes (Helm)

A chart lives in `helm/azdomcp` (deploys the HTTP transport as a `Deployment` +
`Service`, runs unprivileged, PAT from a `Secret`):

```sh
# PAT from an existing Secret (recommended)
kubectl create secret generic azdomcp-pat --from-literal=AZDO_PAT=<token>
helm install azdomcp ./helm/azdomcp \
  --set azdo.serverUrl=https://devops.yildizozan.com \
  --set azdo.collection=DefaultCollection \
  --set image.repository=yildizozan/azdomcp \
  --set azdo.existingSecret=azdomcp-pat
```

Set `azdo.apiVersion` for your server (2022→`7.0`, 2020→`6.0`, 2019→`5.0`),
enable `ingress`/`autoscaling` as needed, and use `azdo.http.stateless=true` if
you scale beyond one replica (MCP sessions are per-pod). See `helm/azdomcp/values.yaml`.

## Configuration

All configuration is via environment variables.

| Env var | Meaning | Default | Required |
|---|---|---|---|
| `AZDO_SERVER_URL` | Base URL incl. scheme/host/port + `/tfs` virtual dir if present, e.g. `https://tfs.company.com:8080/tfs`. **Excludes** the collection. | — | **Yes** |
| `AZDO_PAT` | Personal Access Token. Scopes: *Build (Read)*, *Release (Read)*, *Project and Team (Read)*. | — | **Yes** |
| `AZDO_COLLECTION` | Collection segment | `DefaultCollection` | No |
| `AZDO_API_VERSION` | Core/Build api-version | `6.0` (Server 2020) | No |
| `AZDO_RELEASE_CORE_API_VERSION` | Release definitions / releases list+get api-version | `6.0` | No |
| `AZDO_RELEASE_LOG_API_VERSION` | Release **logs** api-version (needs a preview variant) | `6.0-preview.2` | No |
| `AZDO_CA_CERT` | Path to a PEM CA bundle to trust (for internal CAs) | — | No |
| `AZDO_TLS_INSECURE` | Skip TLS verification — escape hatch only | `false` | No |
| `AZDO_TIMEOUT_SECS` | Per-request HTTP timeout | `60` | No |
| `AZDO_LOG_MAX_BYTES` | Max log **text** bytes before truncation | `262144` (256 KiB) | No |
| `AZDO_JSON_MAX_BYTES` | Max JSON bytes read from the server per tool call; larger responses are an error | `4194304` (4 MiB) | No |
| `AZDO_ZIP_MAX_BYTES` | Max release-logs ZIP download bytes | `26214400` (25 MiB) | No |
| `AZDO_ZIP_MAX_ENTRIES` | Max entries listed from a release-logs ZIP | `500` | No |
| `AZDO_TRANSPORT` | Transport: `stdio` or `http` (Streamable HTTP) | `stdio` | No |
| `AZDO_HTTP_ADDR` | Listen address when `AZDO_TRANSPORT=http` (the Docker image sets `0.0.0.0:8080`) | `127.0.0.1:8080` | No |
| `AZDO_HTTP_PATH` | Streamable HTTP endpoint path | `/mcp` | No |
| `AZDO_HTTP_ALLOWED_ORIGINS` | Comma-separated browser origins that may call the HTTP endpoint; other requests with an `Origin` header get 403 | — | No |
| `AZDO_HTTP_STATELESS` | Serve without persistent MCP sessions (simpler for `curl`/tests) | `false` | No |

### Server version → api-version

| Azure DevOps Server | `AZDO_API_VERSION` |
|---|---|
| 2022 | `7.0` |
| 2020 (default here) | `6.0` |
| 2019 | `5.0` |

If a **release log** call returns HTTP 400 about the version, adjust
`AZDO_RELEASE_LOG_API_VERSION` (the raw server message names the required value);
for release list/get adjust `AZDO_RELEASE_CORE_API_VERSION`.

### `AZDO_SERVER_URL` gotcha

It must include the `/tfs` virtual directory **if** your install uses one, and must
**not** include the collection (that's `AZDO_COLLECTION`). A wrong base produces 404s
that can look like auth errors.

### TLS

With a publicly-trusted certificate, nothing extra is needed. For an internal CA,
set `AZDO_CA_CERT` to a PEM bundle (preferred). `AZDO_TLS_INSECURE=true` disables
verification entirely and is a last resort (a warning is printed to stderr).

## Tools

| Tool | Purpose |
|---|---|
| `list_projects` | Projects in the collection |
| `list_build_definitions` | Build/YAML pipeline definitions in a project |
| `get_build_definition` | One definition's full details (`process`/`yamlFilename`, repo) |
| `list_builds` | Build/pipeline runs (filter by definition/status/result/branch) |
| `get_build` | One build run |
| `get_build_timeline` | Stages → jobs → tasks with each record's log id (multi-stage YAML view) |
| `get_build_logs` | Log index for a build |
| `get_build_log` | One build log's text (optional `start_line`/`end_line`, or `tail_lines`) |
| `list_release_definitions` | Classic release pipeline definitions |
| `get_release_definition` | One release definition (optional `$expand`) |
| `list_releases` | Releases (filter by definition/status) |
| `get_release` | One release with `$expand=tasks`: environments → phases → tasks (ids + `logUrl`) |
| `get_release_logs` | One task's text (via ids or `log_url`, optional `tail_lines`), or a bounded manifest of the aggregate ZIP |

The `list_*` tools return `count` and `has_more`; when `has_more` is true the list may be
incomplete, so raise `list_limit` or narrow the filters.

Typical flows:
- **Build logs:** `get_build_logs` → `get_build_log` (or `get_build_timeline` to find a stage's `log.id`).
- **Release logs:** `get_release` (read each task's integer ids and `logUrl`) → `get_release_logs`
  with `log_url` (preferred) or `environment_id`+`phase_id`+`task_id`. Note: release task ids are
  **integers** (`ReleaseTask.id`); the UUID is `timelineRecordId` and is **not** the log path id.

## Use with an MCP client

Build the binary, then point your client at it. Example `.mcp.json`:

```json
{
  "mcpServers": {
    "azure-devops-server": {
      "command": "./bin/azdomcp",
      "env": {
        "AZDO_SERVER_URL": "https://tfs.company.com:8080/tfs",
        "AZDO_COLLECTION": "DefaultCollection",
        "AZDO_PAT": "${AZDO_PAT}"
      }
    }
  }
}
```

**Never commit a real PAT.** Use an environment-variable reference like `${AZDO_PAT}`
(expanded by the MCP client) or a gitignored local config file. `bin/` and
`.mcp.local.json` are gitignored by default.

Quick manual check (lists the tools):

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"c","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  | AZDO_SERVER_URL=... AZDO_PAT=... ./bin/azdomcp
```

## Agent skill

`skills/azdomcp` teaches an agent how to use these tools: which calls to make, list and
log limits, and connection errors. Install it for Claude Code, Codex and Antigravity:

```sh
./scripts/skill.sh install                 # all three
./scripts/skill.sh install claude          # one (claude | codex | antigravity)
./scripts/skill.sh uninstall codex         # remove one
./scripts/skill.sh uninstall               # remove all
./scripts/skill.sh status
```

It creates a symlink to this repo, so keep the clone in place; if you move it, uninstall
first. Start a new agent session after installing. The skill does not configure the MCP
server itself: do that separately for each agent.

## Transports

By default the server speaks **stdio** (one process per client, launched by the MCP
client). Set `AZDO_TRANSPORT=http` to serve over **Streamable HTTP** instead — useful
for a shared/long-running instance or remote clients. The server listens on
`127.0.0.1:8080` only; to accept remote clients set `AZDO_HTTP_ADDR`, e.g. `:8080`:

```sh
AZDO_SERVER_URL=https://tfs.company.com:8080/tfs \
AZDO_PAT=... \
AZDO_TRANSPORT=http \
./bin/azdomcp
# -> listening on http://127.0.0.1:8080/mcp   (override with AZDO_HTTP_ADDR=:9000)
```

Point an HTTP-capable MCP client at it:

```json
{
  "mcpServers": {
    "azure-devops-server": {
      "type": "http",
      "url": "http://localhost:8080/mcp"
    }
  }
}
```

Quick check with `curl` (stateless mode lets you call tools without a session handshake):

```sh
# start it with AZDO_TRANSPORT=http AZDO_HTTP_STATELESS=true, then:
curl -sS -X POST http://localhost:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

> The HTTP endpoint has no auth of its own — it relies on the single configured PAT and
> exposes whatever that PAT can read. Bind it to localhost or put it behind your own
> auth/proxy; don't expose it publicly.

## Development

```sh
go test ./...      # unit tests (urls, pagination, config)
go vet ./...
```
