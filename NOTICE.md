# Source note

The plugin's Go implementation is independent and communicates directly with
Doubao's native HTTP endpoints without wrapping an external CLI or ACP bridge.

Protocol research benefited from community open-source references:

- `miaocell/magpie-doubao-work-auth` (MIT) — reference for Doubao Work prompt
  flattening, 100 KB compaction boundaries, SSE patch block parsing, quota
  normalization, and ephemeral conversation cleanup.
  Source: https://github.com/miaocell/magpie-doubao-work-auth
- `omc-community` sibling plugins (`omc-zcode-oauth`, `omc-workbuddy-oauth`,
  `omc-trae-oauth`) — CLIProxyAPI v8 C-ABI conventions, metadata preservation,
  and deterministic release packaging.

Doubao and Doubao Work names and logos belong to their respective owners
(ByteDance). This project is not affiliated with or endorsed by ByteDance.

## Logo mapping

- `assets/logo.png` is this plugin's own face in a store: the Doubao Work mark
  drawn on the OMC sticker the ecosystem's plugins share. It identifies the
  plugin rather than the service, and no sign-in card uses it.
- `assets/doubaowork.png` is the Doubao Work mark used by the `doubaowork`
  sign-in entry and QR sign-in page.

`go/assets/` holds the copies the plugin embeds and serves, and they must stay
byte-identical to the files under `assets/`; the test suite compares them.

Doubao and Doubao Work names and logos are used only to identify the service the
plugin signs in to.
