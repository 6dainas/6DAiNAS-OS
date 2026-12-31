# Local AI Copilot

6D AI Copilot is implemented as a release-managed, CPU-only local service. Browser code never
talks to Ollama directly: UI 2.0 calls the authenticated core API, and the core API is the only
client of the loopback Ollama endpoint.

```text
UI 2.0
  -> authenticated GET /v1/copilot/status or POST /v1/copilot/chat
  -> 6DAiNAS core API
  -> http://127.0.0.1:11435
  -> OS-managed Ollama CPU container
  -> qwen3:0.6b
```

## Release-managed runtime

- Runtime: Ollama `0.32.5`, pinned by a per-platform OCI digest.
- Model: `qwen3:0.6b`, pinned to manifest digest
  `sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435`.
- Architectures: `amd64` and `arm64`. Other architectures, including `armv7`, report
  `unsupported`; installation of the rest of 6DAiNAS-OS remains successful.
- Endpoint: `127.0.0.1:11435` only. It is not exposed to the LAN.
- Isolation: the managed container uses a dedicated bridge with inter-container communication
  disabled, a read-only root filesystem, dropped Linux capabilities, `no-new-privileges`, process,
  CPU and memory limits, and a separate model-data directory.
- Coexistence: the managed container and state are namespaced separately and do not modify an
  Ollama application installed by the user from the App Store.

Fresh installs and supported updates run the packaged provisioner automatically after the main OS
payload is healthy. AI provisioning has a bounded execution time: up to 60 minutes for the
3.3 GB runtime image, then up to 15 minutes for the rest. Insufficient resources, an
unavailable registry, a failed model verification, or an unsupported architecture becomes an
explicit Copilot state instead of failing or rolling back an otherwise healthy OS install. After
correcting the host condition, an administrator can retry with:

```bash
sudo 6dainas-ai-retry
```

The retry command is shown by the UI only when the trusted host status says that a retry is
available.

## API and privacy boundary

`GET /v1/copilot/status` reports only the managed provider's trusted state. `POST
/v1/copilot/chat` accepts a bounded list of `user` and `assistant` messages. Both endpoints require
a valid access token; refresh tokens are rejected.

The core API fixes the model, system policy, context/output limits, CPU-only setting and
non-streaming mode. A browser cannot select an arbitrary model or endpoint, supply Ollama options,
replace the system prompt, or invoke tools. Conversations are kept only in bounded browser memory;
the backend does not persist or log prompts and responses. Copilot answers are informational and
must not be presented as live system telemetry or as proof that an administrative action ran.

## Resource and failure behavior

Provisioning requires Docker, a supported 64-bit architecture, at least 4 GiB of RAM, and enough
free Docker/model storage for the pinned image and model. The status contract distinguishes
`ready`, `provisioning`, `admin_disabled`, `unsupported`, `insufficient_resources`,
`model_missing`, `model_mismatch`, and `provider_unavailable`. Chat is enabled only in `ready`.

The packaged systemd unit restarts the managed runtime after Docker or host restarts. Updates use a
generation-scoped model directory and restore the previous runtime configuration when validation
of a new generation fails.

## Important release distinction

Source integration and sandbox deployment do not by themselves mean that an installer has shipped.
Automatic provisioning reaches end users only after these exact files are built into, validated in,
and published as a signed/checksummed 6DAiNAS-OS release artifact.
