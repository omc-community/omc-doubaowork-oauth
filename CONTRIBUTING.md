# Contributing

1. Ensure Go 1.27.1 and Python 3.10+ are installed.
2. Format Go files with `gofmt -w go/*.go`.
3. Run offline tests and static checks:
   ```sh
   make test
   make vet
   bash .github/scripts/test-default-build.sh
   ```
4. Keep `go/dispatch.go` (`pluginVersion`), `go/assets/omc.json` (`plugin_version`), and release tags (`vX.Y.Z`) synchronized.
5. Never commit real session cookies, device tokens, or auth JSON files.
