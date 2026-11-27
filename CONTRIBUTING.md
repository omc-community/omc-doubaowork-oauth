# Contributing to OMC Doubao Work OAuth

`omc-doubaowork-oauth` is part of the [Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa)
ecosystem. It provides native Doubao Work QR code OAuth sign-in, live office
model discovery, OpenAI-compatible execution with tool calls, and normalized
read-only quota for CLIProxyAPI (CPA).

We welcome issues, feedback, and pull requests. Please adhere to the ecosystem
standards described below.

---

## Local Development

### Prerequisites

- Go 1.27.1 with `CGO_ENABLED=1`
- Python 3.10+ (for release tooling tests and native ABI smoke tests)
- `make`, `gcc` (or equivalent C toolchain for `c-shared` builds)

### Building and Testing

All Go dependencies are cached via `go mod download`; tests run without network
access:

```bash
cd go
go mod download

# Run unit tests (with race detector) and static checks offline
GOPROXY=off GOSUMDB=off go test -race ./...
GOPROXY=off GOSUMDB=off go vet ./...

# Run release tooling tests, native build, ABI smoke test and drift checks
cd ..
make test
GOPROXY=off GOSUMDB=off bash .github/scripts/test-default-build.sh
```

The compiled shared library is placed at `build/omc-doubaowork-oauth.so` (or
`.dylib` / `.dll`).

---

## Commit Guidelines

This project follows the **Oh-My-CPA Conventional Commits** standard. Commits
must be atomic, focused, and independently verified.

### Subject Format

```text
<type>(<scope>): <imperative subject>
```

- **Types**:
  - `feat`: A new user-facing feature or configuration option.
  - `fix`: A bug fix or behavioral correction.
  - `refactor`: Code change that neither fixes a bug nor adds a feature.
  - `perf`: A code change that improves performance.
  - `test`: Adding missing tests or correcting existing tests.
  - `docs`: Documentation-only changes.
  - `chore`: Maintenance tasks, build tooling, or release preparations.

- **Scopes**:
  - `oauth`: QR sign-in flows, device registration, `aidSign`, cookie handling, and session refresh.
  - `models`: Model catalog discovery (`brief_list`, SSR fallback), effort mapping, and exclusions.
  - `executor`: Prompt flattening, compaction, SSE parsing, stream pumps, tool calls, and cleanup.
  - `quota`: Read-only quota queries and bucket normalization.
  - `config`: Plugin configuration fields, parsing, and validation.
  - `resources`: Passive asset routes and QR page views.
  - `readme`: Project overview, documentation links, and branding.
  - `tooling`: Makefiles, CI workflows, and release scripts.
  - `release`: Release tags and version bumps.

### Commit Body Structure

Each non-trivial commit body should contain:

1. **Why**: The problem, bug symptom, or user need that prompted the change.
2. **What changed**: The concrete architectural or behavioral changes made.
3. **Boundaries / Exclusions**: What was intentionally not changed or left out of scope.
4. **Verification**: Tests run, edge cases exercised, and live verification results.

---

## Testing & Quality Standards

- **Lowest layer first**: Write regression tests in `go/*_test.go`. A bug fix
  must include a test that reproduces the failure without the fix.
- **Offline & hermetic**: Unit tests must pass with `GOPROXY=off GOSUMDB=off`.
  Never make live network calls in unit tests; use `fakeSender` and injected
  seams (`nowFunc`, `readStreamChunk`, `openHTTPStream`).
- **No flaky sleeps**: Use channels, virtual clocks (`nowFunc`), or injected
  hooks instead of `time.Sleep`.
- **CPA ABI safety**:
  - Catch panics at the C ABI boundary and return `pluginabi.Error` with machine
    codes, HTTP status, and cooldown hints (`RetryAfterSeconds`,
    `CredentialScoped`).
  - Passive management resources must never invoke host callbacks, read auth
    directories, or expose cookies, QR tokens, or device IDs.
  - Never call Doubao's web check-in write endpoint.
  - Keep `go/dispatch.go` (`pluginVersion`), `go/assets/omc.json`
    (`plugin_version`), and release tags (`vX.Y.Z`) synchronized.

---

## Documentation & Language Rules

- **Code & technical prose**: Code comments, commit messages, and primary
  technical documentation (`README.md`, `docs/USAGE.md`, `CONTRIBUTING.md`) are
  written in English.
- **Chinese translations**: User-facing documentation provides a Chinese mirror
  (`README.zh-CN.md`). Keep the English and Chinese versions in sync.
- **Domain vocabulary**: Preserve exact upstream and CPA terminology:
  - Provider identifier: `doubaowork`
  - Plugin identifier: `omc-doubaowork-oauth`
  - Service name: `Doubao Work`

---

## Security & Secrets

- **Zero credential leaks**: Never commit session cookies, CSRF tokens, device
  IDs, QR screenshots, or `doubaowork-*.json` auth files.
- Test fixtures must use synthetic IDs and ephemeral `t.TempDir()`.
- Report security issues privately through GitHub Security Advisories or by
  contacting the maintainer directly.
