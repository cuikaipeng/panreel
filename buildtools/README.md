# PanSou desktop build

The upstream Rust PanSou v2 engine source is pinned by `cmd/prepare`. The `pansou-desktop-*.rs.txt` files add loopback binding, bearer-token authentication, parent-pipe process lifetime, empty-channel enforcement, and a read-only search-progress snapshot endpoint; they do not fork upstream or import upstream default TG channels.

## Toolchain and dependency locking

Engine builds, integration tests, and Cargo license collection use Rust `1.100.0` (`RUSTUP_TOOLCHAIN=1.100.0`) with `--locked` against the pinned upstream `Cargo.lock`. macOS builds set `MACOSX_DEPLOYMENT_TARGET=13.0` to match the application's minimum supported macOS version.

An upstream update changing dependencies or licenses must pass `cargo audit` and license review before publication: run `go run ./cmd/licenses`, review the diff under `resources/licenses/`, and commit the reviewed notices.

## Validate changes

```sh
rustup toolchain install 1.100.0 --profile minimal
rustup target add --toolchain 1.100.0 aarch64-apple-darwin x86_64-apple-darwin # macOS universal
go run ./cmd/prepare -platform darwin/arm64,darwin/amd64
go run ./cmd/licenses -check
PANREEL_ENGINE_TEST=1 go test -count=1 ./internal/engine ./internal/app
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
govulncheck ./...
cargo audit -f .cache/pansou/source/Cargo.lock
```

On Windows, run `go run ./cmd/prepare -platform windows/amd64` natively with MSVC (`x86_64-pc-windows-msvc`). Both desktop CI and independent engine publication check for known vulnerabilities (`govulncheck` for the Go app, `cargo audit` for the Rust engine) and fail before distributing affected builds.
