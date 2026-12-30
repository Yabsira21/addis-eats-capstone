# Blockers & Fixes Log

## 1. `swag init` via `go run` failed with missing `go.sum` entries
- **Symptom:** `go run github.com/swaggo/swag/cmd/swag init` errored on missing `golang.org/x/text` and `github.com/urfave/cli/v2` in `go.sum`.
- **Cause:** `swag` CLI transitive dependencies are not part of the application's runtime `go.mod`/`go.sum`.
- **Fix:** Installed the `swag` binary globally with `go install github.com/swaggo/swag/cmd/swag@v1.16.6` and ran `swag.exe init -g cmd/api/main.go -o docs`.

## 2. `bash ./scripts/audit.sh` returned `Bash/E_ACCESSDENIED` on Windows
- **Symptom:** Running `bash ./scripts/audit.sh` from PowerShell exited with `Bash/E_ACCESSDENIED`.
- **Cause:** Windows WSL `bash.exe` was blocked by sandbox/OS permissions.
- **Fix:** Executed the same 9 security & coherence regex checks directly via PowerShell `Select-String` against `cmd/` and `internal/`.

## 3. Toolchain version mismatch in cross-checked repo (`1.27.4` vs `1.27.3`)
- **Symptom:** `GOTOOLCHAIN=local go test ./...` failed with `go.mod requires go >= 1.27.4 (running go 1.27.3)`.
- **Cause:** `go.mod` pinned a patch version newer than the locally installed Go toolchain.
- **Fix:** Kept our `go.mod` on `go 1.27.3` so builds and tests run cleanly offline with the local toolchain.
