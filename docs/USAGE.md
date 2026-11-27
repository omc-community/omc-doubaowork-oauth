# Usage

## Requirements

- CLIProxyAPI v8 with dynamic plugin support and the quota provider.
- **CPA v8.0.49 or later** to load the plugin (schema version 10).
- **CPA v8.0.51 or later** for the Doubao Work sign-in entry name and mark.
- **CPA v8.0.62 or later** for credential-wide cooldowns (`credential_scoped: true` and `retry_after_seconds`).
- Go 1.27.1 for local builds. Release archives are produced by CI.

## Configuration

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  store-sources:
    - https://raw.githubusercontent.com/omc-community/omc-plugins/main/official.json
  configs:
    omc-doubaowork-oauth:
      enabled: true
      # Simultaneous chat requests per credential (1-10, default 1).
      max_concurrency: 1
      # Doubao CLI build announced to Passport & brief_list (default 2.38.4).
      client_version: "2.38.4"
      # Optional public base URL for the QR sign-in page when CPA is behind
      # a reverse proxy or accessed via OMC's /api/v1/plugin-host proxy.
      # public_base_url: "https://omc.example.com/api/v1/plugin-host"
      # Optional list of model IDs or upstream keys to hide.
      # exclude_models:
      #   - doubao-auto
```

## Sign In

The plugin registers one OAuth login entry: `doubaowork` (**Doubao Work**).

1. Start OAuth login for `doubaowork` from OMC or CPA management.
2. Open the returned URL (`/v0/resource/plugins/omc-doubaowork-oauth/qr?flow=<id>`).
3. Scan the QR code with the **Doubao** mobile app and confirm sign-in.
4. Individual Passport QR codes expire every ~60 seconds and refresh automatically while the 5-minute login flow is active.
5. Once confirmed, CPA persists the credential (`type: "doubaowork"`, `oauth_provider: "doubaowork"`).

> **Remote / Reverse-Proxy Deployments**: By default, the QR page URL uses the origin CPA passes in `BaseURL` (for example `http://127.0.0.1:8317`). If your browser reaches CPA through a public domain or OMC's plugin host proxy, set `public_base_url` in plugin config (for example `https://omc.example.com/api/v1/plugin-host`).

## Models

Models are discovered live per account via `POST /alice/slot/action_bar_v3/brief_list` (with CLI desktop parameters), falling back to `/chat` SSR parsing and a built-in baseline catalogue.

Example model IDs (exact list depends on your Doubao account tier):

- `doubao-auto` (Auto)
- `doubao-seed-lite-7b` (豆包 2.1 Lite)
- `doubao-2.1-turbo` (豆包 2.1 Turbo)
- `doubao-deepseek-v4-1-flash` (DeepSeek V4.1 Flash)
- `doubao-deepseek-v4-pro-ga` (DeepSeek V4 Pro)
- `doubao-glm-5-4` (GLM 5.4)
- `doubao-glm-5-3` / `doubao-glm-5-3-flash`
- `doubao-qwen4-max` / `doubao-qwen3-8-max` / `doubao-qwen3-8-flash`
- `doubao-kimi-k3-1-pro` / `doubao-kimi-k3-1-pro-highspeed` / `doubao-kimi-k3`
- `doubao-mimo-v2-6-pro` / `doubao-mimo-v2-6-flash`

Clients may pass the slug ID (`doubao-glm-5-4`), the unprefixed slug (`glm-5-4`), the upstream key (`person-glm-5-4`), or a provider-prefixed ID (`doubaowork/doubao-glm-5-4`).

## Execution Behavior

- **Pure Native HTTP**: Sends OpenAI Chat Completions directly to `https://www.doubao.com/chat/completion` using the persisted Passport cookies and device ID.
- **Reasoning**: Maps Doubao's `block_type=10040` blocks to OpenAI `reasoning_content`.
- **Tool Calling**: Injects a strict tool protocol into the flattened conversation prompt and parses JSON tool calls back into OpenAI `tool_calls` (including salvage when long arguments are truncated). Plain-text replies stream immediately without full buffering.
- **Prompt Compaction**: Prompts larger than 100 KB UTF-8 are compacted in stages (keeping recent turns, instructions, and tool signatures) to avoid `710010202` rejections on free accounts.
- **Ephemeral Conversation Cleanup**: After each request completes (or fails), the plugin calls `/im/conversation/batch_del_user_conv` (`cmd: 4171`, `conversation_type: 3`) to remove the temporary conversation from the Doubao sidebar.
- **Risk-Control Cooldown**: If Doubao returns `710022004` (captcha/verification challenge), the credential enters a 5-minute cooldown (`HTTP 403`, `credential_scoped: true`). Send one message on `https://www.doubao.com/chat/` to clear verification; the plugin probes `/alice/user/launch` at most once every 30 seconds and resumes early once cleared.
- **Image Inputs**: Text-only in this release; requests containing image attachments return HTTP 400 clearly instead of failing upstream.

## Quota

`quota.fetch` is strictly read-only and queries:

- `POST /alice/commerce/sale/subscription/quota/summary/`
- `POST /alice/commerce/sale/subscription/overview/`
- `POST /alice/commerce/marketing/card/list/`

It never calls Doubao's web check-in mutation endpoint.

## OMC Description Declaration

The plugin embeds `go/assets/omc.json` (`schema_version: 1`) and serves the exact bytes at:

```text
GET /v0/resource/plugins/omc-doubaowork-oauth/omc.json
```

## Build Locally

```sh
cd go
go mod download
GOPROXY=off GOSUMDB=off go test -race ./...
GOPROXY=off GOSUMDB=off go vet ./...
cd ..
make build
make package
```
