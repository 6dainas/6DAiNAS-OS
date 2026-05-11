---
name: core-api build process
description: Build steps, codegen requirements, and embed directives for services/core-api (CasaOS main)
type: project
---

services/core-api builds cleanly with these steps:
1. `go mod download` — no output on success
2. `go generate ./...` — runs oapi-codegen to produce `codegen/casaos_api.go` and `codegen/message_bus/api.go` from local and remote OpenAPI specs; codegen dir is NOT committed
3. `go build -o ./bin/casaos .` — produces 32 MB binary, reports version v0.4.15

**Why:** Two `//go:generate` directives in main.go invoke `oapi-codegen@v1.12.4`. The `codegen/` directory is absent from the repo and must be generated before build. Without it, the package imports will be unresolvable.

**Embed directives in main.go:**
- `//go:embed api/index.html` — Swagger UI HTML; file exists in repo
- `//go:embed api/casaos/openapi.yaml` — OpenAPI spec; file exists in repo
- `//go:embed build/sysroot/etc/casaos/casaos.conf.sample` — default config; file exists in repo
- No UI asset embedding (no CasaOS-UI subdir embed); Makefile references UI/upx but `go build` skips it cleanly

**How to apply:** Always run `go generate ./...` before `go build` for this service. Skip the Makefile. Binary location: `/home/sixdainas/6DAiNAS-OS/services/core-api/bin/casaos`
