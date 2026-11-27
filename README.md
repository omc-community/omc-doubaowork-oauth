<p align="center">
  <img src="assets/logo.png" width="96" height="96" alt="OMC Doubao Work OAuth logo">
</p>

<h1 align="center">OMC Doubao Work OAuth</h1>

<p align="center">
  <a href="https://github.com/WizisCool/oh-my-cpa">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/WizisCool/oh-my-cpa/main/web/src/assets/brand/omc-wordmark-dark.svg">
      <img src="https://raw.githubusercontent.com/WizisCool/oh-my-cpa/main/web/src/assets/brand/omc-wordmark-light.svg" alt="Oh-My-CPA" height="22">
    </picture>
  </a>
</p>

<p align="center">
  Native Doubao Work OAuth login adapted for Oh-My-CPA, compatible with
  <a href="https://github.com/router-for-me/CLIProxyAPI">CLIProxyAPI</a>
</p>

<p align="center">
  <a href="https://github.com/omc-community/omc-doubaowork-oauth/releases"><img src="https://img.shields.io/github/v/release/omc-community/omc-doubaowork-oauth?label=release" alt="Release"></a>
  <a href="https://github.com/omc-community/omc-doubaowork-oauth/actions/workflows/build.yml"><img src="https://github.com/omc-community/omc-doubaowork-oauth/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/CLIProxyAPI-v8+-4f46e5" alt="CLIProxyAPI v8+">
  <img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license">
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

OMC Doubao Work OAuth adds the `doubaowork` provider to CLIProxyAPI. Sign in with
a Doubao Work account from your panel's OAuth flow, and CPA gains live model
discovery from Doubao's office catalogue, OpenAI-compatible execution with tool
calls, and normalized quota — no ACP bridge, no separate process, and no local
Doubao CLI or browser automation.

The plugin is developed and maintained as part of the
[Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa) ecosystem — the self-hosted
control plane and usage console for CLIProxyAPI.

## QR sign-in, no local CLI

Doubao Work signs in through a single OAuth entry (`doubaowork`) producing
`"type": "doubaowork"` credentials. Every request runs over native HTTP inside
CPA using the persisted Passport cookies and desktop device identity.

| Entry | Login identifier | Sign-in resources | API host |
| --- | --- | --- | --- |
| Doubao Work | `doubaowork` | `/v0/resource/plugins/omc-doubaowork-oauth/login` · `/qr` | `https://www.doubao.com` |

On a panel that renders per-entry metadata (CPA v8.0.51+) the entry appears as
its own card with its own name and mark. Loading the plugin needs **CPA
v8.0.49+**, which is where schema 10 first ships; per-entry name and artwork
need v8.0.51+. A rate limit or risk-control challenge cools the whole credential
on **CPA v8.0.62+**; an older host cools only the reporting model.

- Starting a login registers a desktop device, obtains `ttwid`, and fetches a
  Passport QR code signed with `x-tt-passport-aid-sign`.
- The QR page is served through CPA's built-in resource route with no extra TCP
  port and no local callback listener. Because Doubao's desktop Passport flow
  has no external browser login page (`scan-login` is mobile-only), the plugin
  never hardcodes `127.0.0.1`: `auth.login.start` emits a root-relative
  `/v0/resource/plugins/omc-doubaowork-oauth/qr?flow=...` URL by default, and
  the plugin also registers an embedded static login page (`/login`) that runs
  directly inside Oh-My-CPA (`Open plugin page`) and CPAMC across any domain,
  IP, reverse proxy, or subpath without extra configuration.
- Individual Passport QR tokens expire every 60 seconds and refresh silently
  while CPA polls during the 5-minute sign-in window.

## Panel-agnostic by design

Everything user-facing is rendered by the host: the OAuth card, config fields,
static assets and quota views all go through CPA's plugin ABI and management
API. The plugin is first-class in [Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa)
and works the same in CPA's own Management Center or any other panel that speaks
CPA's management API.

OAuth starts and polling use CPA's authenticated management API. Public plugin
resources serve only static marks (`logo.png`, `doubaowork.png`), the optional
`omc.json` description declaration, the static embedded login shell (`/login`,
which starts a flow only on an explicit click through CPA's authenticated
management API), and passive read-only views (`/qr`, `/qr-image`, `/qr-status`)
keyed by an unguessable 32-hex active flow ID. Those routes never invoke host
callbacks, never start a flow on `GET`, and never expose cookies, tokens or
device identifiers.

## Features

- Native Doubao Work QR code OAuth sign-in with automatic 60-second QR refresh
  during the 5-minute login window.
- Periodic Passport session keepalive and verification through
  `security_token_beat` and `account/info/v2`, preserving all host-managed
  credential metadata.
- Live office model discovery from `/alice/slot/action_bar_v3/brief_list`, with
  `/chat` SSR parsing and a shipped 16-model baseline catalogue as fallbacks,
  reasoning effort levels (`low` to `max` / `auto`), and `exclude_models`
  filtering.
- OpenAI chat completions in and out, streaming and non-streaming, including
  `reasoning_content` (`block_type=10040`), function tool calls (`tools`,
  `tool_choice`, `parallel_tool_calls`, fast-path text streaming and truncated
  JSON salvage), and structured output (`response_format`).
- Progressive prompt compaction above 100 KB UTF-8 to avoid free-account
  `710010202` parameter rejections.
- Ephemeral conversation cleanup via `/im/conversation/batch_del_user_conv`
  after each turn so agent traffic does not clutter the Doubao sidebar.
- Normalized read-only quota covering subscription credits, activity bonus
  credits, enterprise credits and marketing cards, without touching web check-in
  write endpoints.
- Per-credential concurrency control (default `1`) and a 5-minute risk-control
  cooldown on `710022004` challenges with 30-second read-only `/alice/user/launch`
  recovery probes.
- Import of existing `"type": "doubaowork"` auth files.

## Installation

Add the official OMC plugin source:

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  store-sources:
    - https://raw.githubusercontent.com/omc-community/omc-plugins/main/official.json
  configs:
    omc-doubaowork-oauth:
      enabled: true
```

Then install `omc-doubaowork-oauth` from the plugin store and open its OAuth
tile in your panel. The store and shared-library name is
`omc-doubaowork-oauth`; the CPA credential provider identifier remains
`doubaowork`. See [docs/USAGE.md](docs/USAGE.md) for login, configuration, quota
and troubleshooting.

Releases are created by GitHub Actions whenever a `v*` tag is pushed.

## Configuration

| Field | Type | Default | Values |
| --- | --- | --- | --- |
| `max_concurrency` | integer | `1` | 1–10 simultaneous chat requests per credential (keep `1` to avoid risk controls) |
| `client_version` | string | `2.38.4` | Doubao CLI version announced to Passport and the model-catalog endpoint |
| `public_base_url` | string | empty | Optional `http`/`https` base URL or root-relative prefix (e.g. `/api/v1/plugin-host` or `/cpa`) prepended to the QR link; empty emits a relative `/v0/resource/plugins/...` path |
| `exclude_models` | array | `[]` | Optional model IDs or upstream keys to hide from model discovery |

## Development

The plugin implementation lives in [`go/`](go/). Tests run without network
access after modules are downloaded:

```sh
cd go
go mod download
GOPROXY=off GOSUMDB=off go test ./...
GOPROXY=off GOSUMDB=off go vet ./...
```

A local native build for the current machine:

```sh
cd go
CGO_ENABLED=1 go build -buildmode=c-shared -o ../build/omc-doubaowork-oauth.so .
```

Use `.dylib` on macOS and `.dll` on Windows. `build/` is ignored by git.

The release workflow builds these artifacts from a tag:

```text
omc-doubaowork-oauth_<version>_linux_amd64.zip
omc-doubaowork-oauth_<version>_linux_arm64.zip
omc-doubaowork-oauth_<version>_darwin_amd64.zip
omc-doubaowork-oauth_<version>_darwin_arm64.zip
omc-doubaowork-oauth_<version>_windows_amd64.zip
omc-doubaowork-oauth_<version>_windows_arm64.zip
checksums.txt
omc-doubaowork-oauth.omc.json
```

Each archive contains the correctly named `omc-doubaowork-oauth.so`,
`omc-doubaowork-oauth.dylib` or `omc-doubaowork-oauth.dll` at its root.
`checksums.txt` covers every archive, and the plugin store verifies the archive
it downloads against it. `omc-doubaowork-oauth.omc.json` is the optional
description declaration described in [docs/USAGE.md](docs/USAGE.md); the bytes
it publishes are the same bytes the plugin embeds and serves.

See [CONTRIBUTING.md](CONTRIBUTING.md) for commit conventions, test expectations,
and ecosystem development standards.

## Project layout

```text
.github/workflows/       CI tests, native builds and tagged releases
.github/scripts/         Release packager, publisher and native ABI smoke test
assets/logo.png          Plugin sticker: the plugin's face in a store
assets/doubaowork.png    Doubao Work mark for the sign-in entry
go/                      Go/cgo plugin implementation and tests
go/assets/               Embedded artwork and the omc.json declaration
docs/USAGE.md            Operator installation and usage guide
```

The Go implementation is independent. Protocol provenance is recorded in
[NOTICE.md](NOTICE.md).

## License

[MIT](LICENSE)
