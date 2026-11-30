# go-text/typesetting in the Gio preview

The replacement in the Gio module is pinned to [go-text/typesetting v0.3.5](https://github.com/go-text/typesetting/tree/v0.3.5), commit `19482bd51f2338e34bacd8cfd3288a04bbadc598`. The Go module archive checksum is `h1:XZPUooClHY0Vf/rFyUyuPRNEkawARaFzLMQcXLSEyPk=`. This snapshot keeps the upstream runtime Go files for all supported platforms, module metadata and both upstream license choices. Nestworth distributes this code under the Unlicense option described in [LICENSE](LICENSE).

The [local patch](../go-text-typesetting-sbix.patch) changes the cached font loader for macOS Apple Color Emoji. Its uncompressed `sbix` table retains an offset index and reads encoded image bytes when a glyph needs them. The cached face owns the original open resource. An invalid index uses the regular loader, and a later read error is logged once per face and returned through the normal glyph fallback. Ordinary fonts and eager reads close the file as soon as loading returns. The system font is provided by macOS.

## Refresh or remove the replacement

1. Use `go mod download -json github.com/go-text/typesetting@v0.3.5` to locate and verify the original archive. Use a writable staging copy of the module. Keep `LICENSE`, `go.mod`, `go.sum` and the non-test `*.go` files. Omit `*_test.go` and the test support directories `testutils`, `test`, `testdata` and `fontconfig_test`.
2. Apply the patch from the staging module root with `patch -p1 < /absolute/path/to/go-text-typesetting-sbix.patch`. For a new upstream version, review and regenerate the patch against its source, update the recorded commit and checksums, and update the required and replaced versions together in the Gio module.
3. From `experiments/gio`, run `go test -mod=readonly -count=1 github.com/go-text/typesetting/font github.com/go-text/typesetting/fontscan` and `go test -mod=readonly -count=1 ./...`. On macOS the dependency tests also compare the system emoji bitmap, extents, advance and source-file lifetime. Use the preview package and an isolated synthetic ledger for native QA after an update.
4. When an upstream release provides equivalent loading and rendering behavior, remove the local replacement, snapshot and patch together. Verify the approved stock upstream dependency with the native build and corresponding coverage before removal.
