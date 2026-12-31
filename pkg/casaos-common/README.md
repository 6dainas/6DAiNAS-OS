# casaos-common

Logging, JWT, gateway and message bus clients, and small helpers that every
service uses. This is our own copy of
[IceWhaleTech/CasaOS-Common](https://github.com/IceWhaleTech/CasaOS-Common)
v0.4.11-alpha4 (Apache License 2.0, see [LICENSE](LICENSE)).

## Decision (December 2026, #57)

The services depended on an alpha release of a library this project does not
control, for logging and token checks among other things. We now keep the code
here and maintain it ourselves:

- Only the packages that are used were copied. `model/notify`, `middleware`,
  `pkg/mod_management`, `utils/file`, `utils/version` and others were left out,
  and with them dependencies such as `mholt/archiver`.
- `utils/commonfile` was moved here from `services/core-api`, because other
  services use it and would otherwise depend on all of core-api.
- The module path is still `github.com/IceWhaleTech/CasaOS-Common`. Changing
  it means touching about 270 imports, and belongs to the rebrand.
- Upstream changes are not merged automatically. Fix bugs here.

Each `go.mod` points to this folder and to `pkg/platform` with a `replace`
line, so a module also builds without the workspace (`GOWORK=off go build ./...`).
