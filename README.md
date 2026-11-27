# OMC Doubao Work OAuth

[中文文档](README.zh-CN.md) · [Usage & Configuration](docs/USAGE.md)

Native **Doubao Work (豆包工作)** provider plugin adapted for [Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa) and compatible with [CLIProxyAPI v8](https://github.com/router-for-me/CLIProxyAPI).

This plugin talks directly to Doubao's native HTTP APIs in pure Go — **no ACP bridge, no `doubao` CLI binary, and no headless browser/CDP dependency**.

## Features

- **Native QR Code OAuth Sign-In (`doubaowork`)**:
  - Registers a desktop device (`device_register` + `ttwid/register`) and fetches Passport QR codes signed with `x-tt-passport-aid-sign`.
  - Serves a self-contained passive QR login page through CPA's built-in resource route (`/v0/resource/plugins/omc-doubaowork-oauth/qr`), requiring zero extra TCP ports.
  - Automatically refreshes Doubao's 60-second QR tokens during the 5-minute sign-in window and keeps Passport sessions healthy via `security_token_beat` + `account/info/v2`.
- **Live Office Model Discovery**:
  - Fetches the account's live `office` model menu directly from `/alice/slot/action_bar_v3/brief_list`, with `/chat` SSR parsing and a built-in baseline catalogue as fallbacks.
  - Supports reasoning effort levels (`low`, `medium`, `high`, `xhigh`, `max`, `auto`) and `exclude_models` filtering.
- **OpenAI-Compatible Execution (Streaming & Non-Streaming)**:
  - Translates OpenAI Chat Completions (`system`, `developer`, `user`, `assistant`, `tool`, `tools`, `tool_choice`, `parallel_tool_calls`, `response_format`) to `/chat/completion` SSE and back.
  - Streams `reasoning_content` (`block_type=10040`) and text incrementally; fast-paths non-tool text responses while buffering and salvaging JSON tool-call envelopes.
  - Progressively compacts oversized prompts over 100 KB UTF-8 to avoid free-account `710010202` rejections.
  - Deletes each ephemeral conversation after completion (`batch_del_user_conv`) so agent traffic does not clutter your Doubao sidebar.
  - Defaults to `max_concurrency: 1` per credential and enforces a 5-minute cooldown with 30-second read-only `/alice/user/launch` recovery probes when Doubao raises a `710022004` verification challenge.
- **Normalized Read-Only Quota**:
  - Reads subscription, bonus/incentive, enterprise, and marketing card quotas from `/alice/commerce/...` endpoints without performing any check-in writes.

## Quick Start

Add the plugin to your CLIProxyAPI config (or install from the OMC / CPA plugin store once released):

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  configs:
    omc-doubaowork-oauth:
      enabled: true
      max_concurrency: 1
      client_version: "2.38.4"
      # Optional: set when accessing CPA through a reverse proxy or OMC host prefix
      # public_base_url: "https://omc.example.com/api/v1/plugin-host"
      # exclude_models:
      #   - doubao-auto
```

See [docs/USAGE.md](docs/USAGE.md) for local build instructions, sign-in details, model naming, quota semantics, and troubleshooting.

## Local Build & Test

```sh
make test
make vet
make build
```

## License

[MIT](LICENSE)
