# Cyber Attack Map telemetry

## Purpose and boundary

The 6D AI Security Cyber Attack Map is a read-only view of local security
observations. It consumes Suricata EVE `alert` records and Fail2Ban ban records,
then optionally enriches public source addresses from a local MaxMind-compatible
MMDB database. It is not a threat-intelligence service, firewall audit,
penetration test, or source-attribution system.

The backend never exposes or persists parsed source/destination addresses, packet
payloads, or complete sensor lines. It retains only bounded, address-redacted rule
metadata (such as a Suricata signature/category or Fail2Ban jail), target service
metadata, and approximate GeoIP evidence. Source grouping uses a machine-local
HMAC key stored with mode `0600`; clients receive only labels such as
`src-a5c1189b2d34`. Coordinates are quantized and must be described as approximate.

## Authenticated API

`GET /v1/security/attack-map` is mounted inside the existing `/v1` JWT middleware.
It accepts:

- `window=1h|6h|24h|7d`
- `severity=all|critical|high|medium|low`
- `sensor=all|suricata|fail2ban`
- `limit=1..500` (default 250)

The response includes source freshness, privacy policy, reconciled totals, and
bounded aggregated observations. Missing sensors remain `unavailable` or
`disabled`; they never become a synthetic healthy state or a fabricated event
count.

## Local storage and limits

Sanitized observations and file checkpoints are stored separately from the main
application database in `/var/lib/6dainas-os/db/security.db`. SQLite WAL mode is
used with one writer, a seven-day default retention window, row and byte caps,
bounded startup reads, bounded line sizes, per-sensor ingest limits, and bounded
API results. The machine-local HMAC key defaults to
`/var/lib/6dainas-os/security/telemetry.key`.

## Configuration

The release sample config contains a `[security]` section. Existing installations
that do not yet contain the section use the same bounded defaults in code.
Important settings are:

```ini
[security]
Enabled = true
SuricataEVEPath = /var/log/suricata/eve.json
Fail2BanLogPath = /var/log/fail2ban.log
Fail2BanJournal = true
GeoIPMMDBPath = /var/lib/6dainas-os/security/DBIP-City-Lite.mmdb
GeoPrecision = region
DatabasePath = /var/lib/6dainas-os/db/security.db
SecretPath = /var/lib/6dainas-os/security/telemetry.key
RetentionHours = 168
MaxObservations = 20000
MaxDatabaseBytes = 67108864
MaxIngestPerSensorMinute = 6000
QueryRequestsPerUserMinute = 120
PollIntervalSeconds = 2
MaxReadBytesPerPoll = 2097152
InitialReadBytes = 4194304
MaxLineBytes = 262144
```

## Sensor provisioning

Supported Debian and Ubuntu release artifacts ship
`/usr/share/6dainas-os/security/provision-security.sh`. A fresh install runs it
after the core configuration and private runtime directories exist but before
the first core start. It installs, validates, and enables Suricata and Fail2Ban,
downloads the current DB-IP City Lite database, and merges the local MMDB path
into `[security]`. The host needs Internet access to its distribution mirrors,
ET Open, and DB-IP during this phase. The automatic IDS profile requires at
least 2 GiB RAM; 4 GiB or more is recommended.

An update runs the same independently transactional provisioner only after the
OS payload passes health checks and commits. A sensor download or validation
failure therefore leaves the healthy OS update installed and restores the
previous sensor files and service policy. The update log records a partial
security result and the retry command:

```bash
sudo /usr/share/6dainas-os/security/provision-security.sh
```

The first managed provisioning enables both validated sensors. Later runs
preserve an administrator's explicit stopped, disabled, or masked policy. Each
run keeps rollback material under `/var/backups/6dainas-os-security`; only the
two newest committed backups are retained, while incomplete recovery evidence
is never removed automatically.

For Suricata, enable EVE JSON and retain only the alert/minimal health records
needed by this feature. Do not enable packet or payload logging for the map.
The collector accepts only `event_type: "alert"`; other EVE records are ignored.
An `allowed` alert is an observation, not a block. Only explicit drop/reject
evidence is labeled blocked.

Suricata EVE priority and enforcement are rendered conservatively:

- priority 1 with an explicit drop/reject is `critical`;
- priority 1 without enforcement is `high`;
- priority 2 is `medium`; and
- priority 3, missing, or lower-priority informational rules are `low`.

Suricata's own parser diagnostics use the exact category
`Generic Protocol Command Decode` and a `SURICATA ` signature prefix. Those
records remain in EVE for sensor tuning, but the map producer does not ingest
them because they are not remote-attack evidence. The predicate is deliberately
narrow: Emerging Threats and administrator-defined rules remain visible even
when they use a similar category.

For Fail2Ban, the managed profile enables only the systemd-backed `sshd` jail,
uses nftables, and excludes loopback, the detected local administration network,
RFC1918 ranges, and the Tailscale CGNAT range to reduce remote lockout risk. The
collector itself remains read-only and does not add, remove, or reconcile
firewall rules.

## GeoIP database

Runtime lookups are local only. The collector makes no third-party GeoIP request
per event. The provisioner downloads the current DB-IP City Lite MMDB over
HTTPS, verifies its expanded SHA1 against the digest published on the official
DB-IP download page, applies bounded gzip/MMDB validation, and installs it mode
`0600`. The database is downloaded at install/update time rather than bundled in
GitHub release artifacts. DB-IP City Lite is CC BY 4.0; the UI and installed
attribution file identify DB-IP as the data source.

When no valid database is present, events remain available but unlocated, and
the GeoIP sensor reports `unavailable`. The frontend draws no marker without
validated server coordinates.

Before GeoIP enrichment, the producer excludes special-use address space and
every network attached to an active local interface. This includes a globally
routable IPv6 prefix assigned to the NAS. Consequently, local and outbound
observations can remain in the event list but cannot be plotted as remote
origins. Coordinates for eligible remote sources are still approximate and are
not evidence of attribution.

The offline basemap is generated from the public-domain Natural Earth 1:50m
physical-land dataset. Both the map and observation markers use the same true
2:1 equirectangular coordinate system (`x = longitude + 180`,
`y = 90 - latitude`); valid coordinates are never shifted away from map edges.
The generated SVG is included in the UI release, so rendering does not depend on
an Internet tile provider. Source version, checksum, and regeneration details
are recorded in `apps/ui-v2.0/src/assets/maps/README.md`.

## Container and sandbox behavior

The development container is not granted host networking, packet-capture
capabilities, host journal access, or firewall authority. It therefore reports
host IDS sensors unavailable unless an administrator explicitly mounts a
read-only replay source. Test fixtures live outside the production application
graph and are used only for parser, UI, and visual-regression tests.
