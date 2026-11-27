# Usage

## Requirements

- CLIProxyAPI v8 with dynamic plugin support and the quota provider.
- A CPA build that accepts the plugin's declared ABI and RPC schema: the plugin
  registers ABI 1 and schema 10 from its pinned SDK, and an older host refuses
  it at registration with `plugin schema version 10 is not supported`.
- **CPA v8.0.49 or later** to load the plugin (schema 10 first shipped there),
  and **CPA v8.0.51 or later** for the Doubao Work sign-in card's own name and
  mark. On an older host the entry still works using the plugin's own name and
  logo.
- **CPA v8.0.62 or later** for credential-wide cooldowns: an account-level `429`
  or `710022004` challenge cools every model of the credential. An older host
  ignores the scope and cools only the reporting model.
- Go 1.27.1 for local development. Release builds are produced by CI.

## Install from the plugin store

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  store-sources:
    - https://raw.githubusercontent.com/omc-community/omc-plugins/main/official.json
  configs:
    omc-doubaowork-oauth:
      enabled: true
      max_concurrency: 1
      client_version: "2.38.4"
      # Optional public base URL when CPA is behind a proxy or OMC host prefix.
      # public_base_url: "https://omc.example.com/api/v1/plugin-host"
      # Optional list of model IDs or upstream keys to hide from discovery.
      # exclude_models:
      #   - doubao-auto
```

Use CPA's plugin store to install `omc-doubaowork-oauth`, or call:

```text
POST /v0/management/plugin-store/omc-doubaowork-oauth/install
POST /v8/management/plugins/store/omc-doubaowork-oauth/install
```

Add `?version=<version>` to install a specific release. The store requires the
release to carry `omc-doubaowork-oauth_<version>_<os>_<arch>.zip` and
`checksums.txt`, and verifies the archive against the checksum before unpacking
it.

The archive contains one library file and is installed under
`<plugins-dir>/<os>/<arch>/` as `omc-doubaowork-oauth-v<version>.so`, `.dylib`
or `.dll`, depending on the target platform: the installed version is part of
the file name. CPA also loads a hand-placed unversioned
`omc-doubaowork-oauth.so`; that file carries no version, so a pinned version in
`plugins.configs` does not match it. Restart CPA if it reports that the loaded
plugin must be replaced.

Manual layout, for the version you install:

```text
<plugins-dir>/linux/amd64/omc-doubaowork-oauth-v<version>.so
<plugins-dir>/linux/arm64/omc-doubaowork-oauth-v<version>.so
<plugins-dir>/darwin/amd64/omc-doubaowork-oauth-v<version>.dylib
<plugins-dir>/darwin/arm64/omc-doubaowork-oauth-v<version>.dylib
<plugins-dir>/windows/amd64/omc-doubaowork-oauth-v<version>.dll
<plugins-dir>/windows/arm64/omc-doubaowork-oauth-v<version>.dll
```

## Description declaration

A release publishes an optional `<plugin_id>.omc.json` (`schema_version` 1) with
localized descriptions. The file is `omc-doubaowork-oauth.omc.json` and the
plugin serves the same bytes at:

```text
GET /v0/resource/plugins/omc-doubaowork-oauth/omc.json
```

The parts that matter here:

- `plugin_id` is `omc-doubaowork-oauth`, and `plugin_version` is the release
  version without a leading `v`. A document naming another id or version is
  ignored, not guessed at.
- `i18n.description` carries `zh`, `en`, `zh-Hant` and `ms`; each value is plain
  text.
- It declares no menu, settings label or action, and it never changes the plugin
  name, logo or the description CPA's store already shows.
- CPA serves plugin resources without management authentication, and answers 404
  for them in Home mode. When the resource is unavailable, a reader uses the
  release asset; when neither exists, the description in the official plugin
  source is the result.

The served body is never re-serialized: the plugin embeds the same file that
packaging copies into the release, so served and published bytes are comparable
by hash. Bump the file together with the plugin version.

## Build locally

```sh
cd go
go mod download
GOPROXY=off GOSUMDB=off go test ./...
GOPROXY=off GOSUMDB=off go vet ./...
CGO_ENABLED=1 go build -buildmode=c-shared -o ../build/omc-doubaowork-oauth.so .
```

Name the output with your platform's suffix: `.so` on Linux, `.dylib` on macOS,
`.dll` on Windows. `build/` is ignored by git. Official release artifacts for
Linux, macOS and Windows on both amd64 and arm64 are built by the release
workflow when a `v*` tag is pushed.

## Sign in

The plugin registers one OAuth login entry:

| Entry identifier | Display name | Sign-in resource | API host |
| --- | --- | --- | --- |
| `doubaowork` | Doubao Work | `/v0/resource/plugins/omc-doubaowork-oauth/qr` | `https://www.doubao.com` |

Start a login through CPA's shared OAuth endpoint:

```text
GET /v8/management/oauth/auth-url?provider=doubaowork
```

The caller must supply the management key in the `Authorization: Bearer ...`
header. Do not put the key in a URL. Open the URL returned by CPA in a browser
and scan the QR code with the Doubao mobile app.

Public plugin resources serve only the static `logo.png`, `doubaowork.png` and
`omc.json` assets, plus the passive read-only QR views (`/qr`, `/qr-image`,
`/qr-status`) keyed by an active 32-hex flow ID. Unknown paths or inactive flows
answer 404, non-GET requests answer 405, and those routes never invoke host
callbacks or expose secrets.

### Flow

1. The plugin calls `POST https://api-normal.doubao.com/service/2/desktop/device_register/`
   and `POST https://www.doubao.com/ttwid/register/`, then fetches a Passport QR
   code from `GET https://accounts.doubao.com/passport/web/get_qrcode/` signed
   with `x-tt-passport-aid-sign`.
2. The plugin stores the active flow in memory keyed by a 16-byte random hex ID,
   seals the flow ID and expiry into CPA's opaque state, and returns the passive
   `/qr?flow=<id>` URL.
3. Open the QR page and scan it with the Doubao mobile app. While CPA polls
   `check_qrconnect`, the `/qr-status` view reflects `pending` → `scanned` →
   `success` and automatically reloads `/qr-image` whenever a 60-second Passport
   QR token is refreshed.
4. Once confirmed, the plugin absorbs the `.doubao.com` Passport session
   cookies, verifies the account with `GET /passport/account/info/v2/` (rejecting
   visitor accounts), and resolves `assistant_bot_id` and region via
   `POST /alice/user/launch`.
5. CPA saves the auth record and the plugin immediately scrubs all cookies, QR
   tokens and QR PNG bytes from memory.

The opaque state CPA carries is sealed with AES-256-GCM under
`<auth-dir>/.doubaowork-oauth-state.key` and expires after 5 minutes. Keep the
auth directory private and writable.

Poll a pending flow with the state CPA returned:

```text
GET /v8/management/oauth/status?state=<opaque-state>
```

`/v0/management/get-auth-status?state=<opaque-state>` is the v0 alias. Cancel
with `DELETE /v8/management/oauth/session?state=<opaque-state>` (or
`DELETE /v0/management/oauth-session?state=<opaque-state>`). Active flows are
also cleared when CPA quiesces or unloads the plugin.

### Remote deployments

By default, the QR page URL uses the origin CPA passes in `BaseURL` (for example
`http://127.0.0.1:8317`). When your browser reaches CPA through a public domain,
reverse proxy, or OMC's `/api/v1/plugin-host` mount, set `public_base_url` in
`plugins.configs.omc-doubaowork-oauth`:

```yaml
plugins:
  configs:
    omc-doubaowork-oauth:
      enabled: true
      public_base_url: "https://omc.example.com/api/v1/plugin-host"
```

Because `/qr` references `./doubaowork.png`, `./qr-image` and `./qr-status`
relatively, the page works directly on CPA, through OMC's plugin host proxy, and
behind subpath proxies.

### Credential

The saved file is `doubaowork-<hash>.json` and carries `"type": "doubaowork"`,
`"oauth_provider": "doubaowork"`, the account UID and display name, resolved
`bot_id`, `country`, desktop `device_id` / `install_id` / `web_id`, `ttwid`, and
the `.doubao.com` session cookies. Its card label is the account's screen name,
else the UID.

During `auth.refresh`, concurrent refreshes for one credential share a single
flight, send `POST /passport/doubao/security_token_beat/`, validate the session
with `GET /passport/account/info/v2/`, absorb refreshed `Set-Cookie` headers,
and preserve all host-managed metadata (`note`, `prefix`, `priority`,
`proxy_url`, and the rest). An expired or visitor session returns `401`
(`reauth_required`). Existing `"type": "doubaowork"` auth files are recognized
and republished on reload without losing host-managed metadata.

## Models and routing

The plugin discovers the account's live `office` models from
`POST https://www.doubao.com/alice/slot/action_bar_v3/brief_list` using CLI
desktop query parameters (`aid=1072024`), skipping entries marked
`subscribe_config.need_upgrade`. If `brief_list` is unavailable, it falls back
to parsing `"modeSelectData"` from `GET https://www.doubao.com/chat` SSR HTML
unioned with a shipped 16-model baseline catalogue.

- Model IDs use a lowercase `doubao-` slug (`doubao-auto`, `doubao-seed-lite-7b`,
  `doubao-2.1-turbo`, `doubao-deepseek-v4-1-flash`, `doubao-deepseek-v4-pro-ga`,
  `doubao-glm-5-4`, `doubao-glm-5-3`, `doubao-glm-5-3-flash`, `doubao-qwen4-max`,
  `doubao-qwen3-8-max`, `doubao-qwen3-8-flash`, `doubao-kimi-k3-1-pro`,
  `doubao-kimi-k3-1-pro-highspeed`, `doubao-kimi-k3`, `doubao-mimo-v2-6-pro`,
  `doubao-mimo-v2-6-flash`). Clients may also pass the unprefixed slug, the
  upstream `model_item_key`, the display name, or a `doubaowork/` prefix.
- Reasoning levels (`low`, `medium`, `high`, `xhigh`, `max`, `auto`, or numeric
  `3`–`8`) are mapped from each model's `reasoning_effort_config`.
- The live catalogue is cached per UID for 5 minutes and filtered by
  `exclude_models`.

Execution is OpenAI chat completions in and out via
`POST https://www.doubao.com/chat/completion`:

- `system`, `developer`, `user`, `assistant` and `tool` messages, along with
  `tools`, `tool_choice`, `parallel_tool_calls` and `response_format`, are
  encoded into the conversation prompt. Prompts larger than 100 KB UTF-8 are
  compacted in three progressive stages to avoid `710010202` rejections on free
  accounts.
- Doubao SSE patch events (`SSE_ACK`, `FULL_MSG_NOTIFY`, `STREAM_MSG_NOTIFY`,
  `STREAM_CHUNK`, `CHUNK_DELTA`, `SSE_REPLY_END`) are translated into OpenAI
  completions or SSE chunks. `block_type=10040` blocks emit as
  `reasoning_content`.
- For streaming requests with tools enabled, `reasoning_content` streams
  immediately and plain-text answers fast-path stream as soon as the first
  non-whitespace token does not start a JSON/fenced tool envelope; JSON tool
  envelopes buffer until complete, with salvage for truncated tool JSON.
- After every turn (success or error), the plugin deletes the ephemeral
  conversation with `POST /im/conversation/batch_del_user_conv` (`cmd: 4171`,
  `conversation_type: 3`).
- Image attachments are rejected clearly with HTTP `400` because this plugin is
  text-only.
- Token counting is not supported and answers `501`.

## Quota

```text
GET  /v8/management/plugins/omc-doubaowork-oauth/quota
POST /v8/management/plugins/omc-doubaowork-oauth/quota
{"auth_index":"<auth index>"}
```

`GET` describes the provider: `doubaowork`, display name `Doubao Work`, reset
not supported. `POST` fetches the account's quota strictly read-only from:

- `POST https://www.doubao.com/alice/commerce/sale/subscription/quota/summary/`
- `POST https://www.doubao.com/alice/commerce/sale/subscription/overview/`
- `POST https://www.doubao.com/alice/commerce/marketing/card/list/`

The plugin never calls Doubao's web check-in mutation endpoint. Subscription
credits, activity bonus credits, enterprise credits and active cards are
normalized into quota buckets and summary metrics. Resets happen on Doubao's own
subscription cycle.

## Error handling

Upstream refusals are classified by Doubao's gateway error codes and HTTP
status:

| Upstream | Client sees |
| --- | --- |
| HTTP `401`, or code `710012000` / `710012001` | `401` (`reauth_required`), sign-in expired, sign in again |
| HTTP `429`, or code `710012004` | `429` (`rate_limited`), credential-scoped, `retry_after_seconds` >= 15 |
| Code `710022004` (risk-control / captcha challenge) | `403` (`captcha_required`), credential-scoped, 5-minute cooldown (`retry_after_seconds: 300`) |
| HTTP `400`, or code `710010202` / `710020202` | `400` (`invalid_request`) |
| Other HTTP `403` | `403` (`forbidden`) |
| Other upstream statuses, or a transport failure | `502` / `503` |

Other behaviour worth knowing:

- When `710022004` triggers cooldown, the plugin pauses upstream chat calls for
  5 minutes instead of hammering Doubao and escalating risk controls. Send one
  message manually on `https://www.doubao.com/chat/` to clear verification; the
  plugin probes read-only `/alice/user/launch` at most once every 30 seconds and
  resumes early once cleared.
- Streaming requests peek initial SSE frames before committing a `200` stream so
  an upstream refusal inside an `OK` response keeps its real HTTP status.
- Panics are caught at the plugin boundary and answered as a machine-coded
  error, and client-facing messages never carry cookies, tokens or internal
  paths.

## Troubleshooting

- **The provider is absent:** enable the global `plugins` switch and
  `plugins.configs.omc-doubaowork-oauth.enabled`, then restart CPA if the
  library was replaced.
- **QR page returns 404:** the login flow expired (5-minute limit), completed,
  was cancelled, or the plugin reloaded. Start a new login from the panel.
- **QR link points to `127.0.0.1` on a remote server:** configure
  `public_base_url` under `plugins.configs.omc-doubaowork-oauth` to match the
  public CPA origin or OMC `/api/v1/plugin-host` URL.
- **`Doubao Work sign-in has expired; sign in again`:** the Passport session
  cookie expired or was revoked. Start a new QR sign-in.
- **`captcha_required` / risk-control cooldown:** open
  `https://www.doubao.com/chat/` with the same account and send one message to
  clear verification, keep `max_concurrency: 1`, and wait for the automatic
  30-second recovery probe or 5-minute cooldown.
- **`model ... is not available from Doubao Work now`:** check your account's
  discovered model list and verify the model is not hidden by `exclude_models`
  or gated behind an upgrade (`need_upgrade`).
- **Login fails with `CPA auth directory unavailable`:** configure a private,
  writable CPA auth directory so the plugin can store `.doubaowork-oauth-state.key`.
