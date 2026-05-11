---
name: core-api v2 route panic
description: core-api panics on GET /v2/casaos/* routes (index OOB at v2.go:122); safe liveness probe is GET /
type: project
---

All `/v2/casaos/*` routes on core-api (port 36863) cause a runtime panic: `index out of range [0] with length 0` at `services/core-api/route/v2.go:122`. The panic recovery closes the connection producing curl exit 52 / HTTP 000. This is the nil-pointer bug that was partially fixed in Phase 1 but not fully resolved for the v2 router's route handler.

**Why:** The v2 router attempts to index into a slice (likely request path segments or a middleware-populated slice) before confirming it has elements.

**How to apply:** Use `GET /` (returns 200, empty body) as the core-api liveness probe in healthcheck.sh. Do not use any `/v2/casaos/*` endpoint for health checks until the v2 router panic is fixed. Storage-service does not write `local-storage.url` to /var/run/casaos/ in the current build — use `ss -tlnp` grep on `casaos-local-st` to discover its port (currently 36101).
