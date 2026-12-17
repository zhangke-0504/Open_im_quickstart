# Repository Guidelines

## Project Structure & Learning Workflow

This Go module recreates OpenIM Server one feature at a time. Keep each change small enough to explain and verify independently. When guiding a learner, explain the next step and let them write the implementation unless they explicitly request code changes.

- `learning/plans/` holds learning plans. Treat `learning/other_projects/open-im-server-main/` as read-only reference material. Never edit, commit, or build against it.
- `scripts/deps/main.go` launches Windows development services, not the IM server. `scripts/kafka.properties` configures the local broker.
- `config/` contains connection settings and templates. `.local/` holds tools, caches, data, and logs.

## Build, Test & Development Commands

Run these from the repository root in Windows PowerShell:

```powershell
.\setup.ps1            # First setup: install tools and generate local configuration
. .\env.ps1            # Activate the project toolchain in each new terminal
go mod verify          # Verify downloaded modules
go build ./...         # Compile all packages
go test ./...          # Run package tests
go vet ./...           # Check for common Go mistakes
go run ./scripts/deps  # Start MongoDB, Redis, etcd, Kafka, and MinIO
```

Wait for five `OK` messages and `Ready`. In another activated terminal, run `go run ./scripts/deps -check` to verify connectivity. Stop services with `Ctrl+C` in the original terminal.

## Coding Style & Naming

Run `gofmt -w` on changed Go files. Use tabs for Go indentation, lowercase package names, `MixedCaps` for exported identifiers, and `mixedCaps` for unexported ones. Use `github.com/zhangke-0504/Open_im_quickstart` for internal imports. Keep external `github.com/openimsdk/...` dependencies intact.

## Testing Guidelines

Use Go's `testing` package. Place `*_test.go` files beside the code they exercise and name tests `TestXxx`. Cover success and failure cases. Keep unit tests independent of running services. No coverage threshold is configured.

## Configuration & Security

Avoid `go mod tidy` during early lessons: it removes dependencies reserved for later features. Edit `config/*.example.yml` for shared defaults. Never commit generated credentials, `.env`, or `.local/`.

## Commits & Pull Requests

History contains only `Initial commit`, so no message convention is established. Use short imperative subjects such as `Add Redis connection checks`. Keep each PR focused on one learning step. Describe the change, list verification commands and results, and link related issues when applicable.
