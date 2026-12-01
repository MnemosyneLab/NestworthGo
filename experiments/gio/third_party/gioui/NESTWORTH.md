# Gio renderer source in the preview

The Gio module uses a local source snapshot of [Gio v0.10.3](https://git.sr.ht/~eliasnaur/gio/refs/v0.10.3), commit `6cc1cf3ea6cbf63fc4a9d6abc45edd4a25930b91`. Its Go module archive checksum is `h1:ZiJ4CRvmPQEl2Ee0lK6JQ9WepiA628YmbjibiBVnBTw=`. The snapshot carries the upstream [license](LICENSE), which is also shipped in the preview package.

The [local patch](../gioui-mask-atlas.patch) applies a short retention period to macOS Metal coverage and intersection mask atlases. A texture remains available for a quick return to higher demand. After three seconds at zero demand or with the padded request using at most half its area, the renderer releases its owning reference without requesting a frame. The next frame allocates to its actual request. Normal rendering and teardown serialize with retirement. Metal command buffers keep native resources available until execution completes. Opacity atlases use the existing retention policy.

## Refresh or remove

1. Run `go mod download -json gioui.org@v0.10.3` to locate and verify the archive. Copy `LICENSE`, `go.mod`, `go.sum`, and runtime `.go`, `.m`, `.h`, `.c` and `.java` files to a writable staging directory. Omit dot paths, `*_test.go`, and the `testdata` and `rendertest` directories. The files needed by the current module's supported builds are included in the snapshot.
2. From the staged module, apply `patch -p1 < /absolute/path/to/gioui-mask-atlas.patch`. When upgrading Gio, review and regenerate the patch against the changed renderer, update the recorded checksums, and update both the required and replaced versions. Check the upstream license and preview package resource at the same time.
3. From `experiments/gio`, run `go test -mod=readonly -count=1 gioui.org/gpu` and the affected Gio package tests. On macOS, build the preview and use an isolated synthetic ledger to verify normal layout, rapid grow/shrink reuse and the first frame after retirement.
4. When Gio offers equivalent behavior, remove the replacement, snapshot and patch together. Source the current license for the preview package and repeat the same native workload before removal.
