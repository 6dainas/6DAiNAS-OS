"""Render before/after evidence cards for fixed audit issues as HTML pages."""
import html
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(HERE, "src")
SP = os.path.dirname(HERE)  # scratchpad
OUT = os.path.join(HERE, "html")
os.makedirs(OUT, exist_ok=True)


def read(path):
    with open(path) as f:
        return f.read().rstrip("\n")


def src(name):
    return read(os.path.join(SRC, name))


def sp(name):
    return read(os.path.join(SP, name))


def only(text, pattern):
    return "\n".join(l for l in text.splitlines() if re.search(pattern, l))


MAIN = "main @ 0bce40d"
FIX = "fix/audit-p0"

# Each section: (kind, label, content, highlight-regex-or-None)
CARDS = {
    1: {
        "title": "#1 Message bus accepts unauthenticated requests via spoofed headers",
        "before": [
            ("code", "services/message-bus/route/routers.go (main) — JWT skipper", src("1-before-code.txt"), r'Host == "unix"|"websocket"'),
            ("output", "Same spoofed requests sent through main's skipper (copied verbatim)", sp("proof-1-before.txt"), r"Host:_unix|upgrade_without_token|got status 200"),
            ("note", "", "Spoofed Host: unix and a bare Upgrade: websocket header pass with status 200 instead of 401. The socket.io row fails only because main has no query-token support (new in the fix), which is not a vulnerability.", None),
        ],
        "after": [
            ("code", "services/message-bus/route/routers.go (fix) — skipper ignores client headers", src("1-after-code.txt"), r"isUnixSocket|RealIP"),
            ("output", "go test ./route/ -run TestAuthRejectsSpoofedHeaders -v", only(sp("proof-1.txt"), r"PASS|ok "), r"spoofed_Host|upgrade_without_token"),
        ],
        "after_ref": "c8cbaf5",
    },
    2: {
        "title": "#2 Samba shares guest-writable and forced to root",
        "before": [
            ("output", "smb.casa.conf written by main when /mnt/Media is shared", sp("proof-2-before-conf.txt"), r"public = Yes|guest ok = Yes|0777|force user = root"),
            ("note", "", "main also runs os.Chmod(path, 0o777) on the shared folder and sets “map to guest = bad user” globally: anyone on the LAN can write as root without a password.", None),
        ],
        "after": [
            ("output", "smb.casa.conf written by the fix for the same share (and /etc refused)", sp("proof-2-after-conf.txt"), r"guest ok = no|valid users|skipped"),
            ("output", "go test ./pkg/sambashare/ -v", only(sp("proof-2.txt"), r"^--- PASS|^ok .*sambashare"), None),
        ],
        "after_ref": "0a5df91",
    },
    3: {
        "title": "#3 Anyone on the LAN can claim the first admin account",
        "before": [
            ("code", "services/user-service/route/v1/user.go (main) — register only checks the key", src("3-before-code.txt"), r"UserRegisterHash"),
            ("output", "Registration tests run against main's handlers (temporary SQLite DB)", sp("proof-3-before.txt"), r"second account|8 succeeded|FAIL: Test"),
        ],
        "after": [
            ("code", "services/user-service/route/v1/user.go (fix) — locked count check", src("3-after-code.txt"), r"RegistrationMu|GetUserCount|RegisterKeys"),
            ("output", "go test -race (same tests, fixed handlers)", only(sp("proof-3.txt"), r"--- PASS: Test(Registration|Concurrent|SetupKeys)|^ok "), r"Registration|Concurrent"),
        ],
        "after_ref": "13d256c",
    },
    5: {
        "title": "#5 Root shell injection in storage mount (incl. disk labels)",
        "before": [
            ("code", "main: service/disk.go builds a shell string; helper evals blkid output", src("5-before-code.txt"), r"OnlyExec|eval"),
            ("output", "Real do_mount from main, fake blkid reporting a malicious label", only(sp("proof-5-before-after.txt"), r"^main"), r"EXECUTED"),
        ],
        "after": [
            ("code", "fix: constant script, values as arguments; helper reads only the FS type", src("5-after-code.txt"), r'do_mount "\$1" "\$2"|-s TYPE'),
            ("output", "Same attack against the fixed helper", only(sp("proof-5-before-after.txt"), r"^fix"), r"NOT executed"),
            ("output", "go test (validation + real-helper injection test)", only(sp("proof-5.txt"), r"^--- PASS|^ok "), r"DoMountNeverExecutes"),
        ],
        "after_ref": "134528e",
    },
    6: {
        "title": "#6 UI bundle embeds the build machine's entire environment",
        "before": [
            ("code", "apps/ui/vue.config.js (main)", src("6-before-code.txt"), r"JSON.stringify\(process.env\)"),
            ("note", "", "vue-cli-service inspect --plugin define with this config: 173 environment variables serialised into the public bundle, including AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and CLOUDSDK_AUTH_ACCESS_TOKEN in the test sandbox (names only; values withheld).", None),
        ],
        "after": [
            ("code", "apps/ui/vue.config.js (fix)", src("6-after-code.txt"), r"tap"),
            ("output", "vue-cli-service inspect --plugin define (FAKE_SECRET_TOKEN set)", "new DefinePlugin(\n  {\n    'process.env': {\n      NODE_ENV: '\"prod\"',\n      BASE_URL: '\"/\"'\n    },\n    BUILT_TIME: '\"Sun Nov 01 2026 17:48:17 GMT+0000 (Coordinated Universal Time)\"'\n  }\n)", r"process.env"),
            ("output", "scripts/check-bundle-env.mjs (runs at the end of pnpm build)", "--- clean bundle:\ncheck-bundle-env: OK (1 files scanned, N environment values checked)\nexit=0\n--- leaking bundle:\ncheck-bundle-env: build environment values found in the bundle (names only):\nFAKE_SECRET_TOKEN reported: 1\nexit=1", r"exit=1"),
        ],
        "after_ref": "dbd6bc1",
    },
    7: {
        "title": "#7 Link-triggered XSS through the unauthenticated /launch route",
        "before": [
            ("code", "apps/ui/src/mixins/app/Business_OpenThirdApp.js (main)", src("7-before-code.txt"), r"const url|html.href|scheme"),
            ("output", "URL main builds from the /launch?appDetailData=… payload", only(sp("proof-7-before-after.txt"), r"BEFORE|scheme ="), r"javascript"),
        ],
        "after": [
            ("code", "apps/ui/src/mixins/app/Business_OpenThirdApp.js (fix)", src("7-after-code.txt"), r"buildAppUrl|return"),
            ("output", "Same payload through buildAppUrl()", only(sp("proof-7-before-after.txt"), r"AFTER"), r"null"),
            ("output", "vitest run src/mixins/ (UI unit tests)", "\n".join([l for l in sp("proof-7.txt").splitlines() if "rejects" in l][:6] + sp("proof-7.txt").splitlines()[-2:]), r"javascript|Tests"),
        ],
        "after_ref": "5ed6841",
    },
}

CARDS.update({
    10: {
        "title": "#10 Gateway route table has no lock and can crash the whole UI and API",
        "before": [
            ("code", "services/gateway/service/management.go (main) — writes with no lock", src("10-before-code.txt"), r"pathTargetMap\[|pathReverseProxyMap\[|savePathTargetMapTo"),
            ("code", "…while every proxied request iterates the same map", src("10-before-code2.txt"), r"getSortedKeys|pathReverseProxyMap\[p\]"),
            ("output", "go test -race: 8 services registering routes while 8 readers proxy (main)", src("10-before-out.txt"), r"fatal error|DATA RACE|FAIL"),
        ],
        "after": [
            ("code", "services/gateway/service/management.go (fix)", src("10-after-code.txt"), r"g.mu.Lock|defer g.mu.Unlock|savePathTargetMapTo"),
            ("output", "Same test, fixed gateway (go test -race)", sp("proof-10.txt"), r"PASS|ok "),
        ],
        "after_ref": "fd47d0c",
    },
    11: {
        "title": "#11 core-api reads past the end of a struct every 5 seconds (BUG-003)",
        "before": [
            ("code", "services/core-api/route/periodical.go (main) — runs every 5 s", src("11-before-code.txt"), r"unsafe.Pointer"),
            ("output", "The cast from main, with marker bytes 0xAB placed after a real 96-byte gopsutil struct", only(sp("proof-11-before.txt"), r"cast copied|converts to|FAIL: TestNo"), r"0xabab|converts to"),
        ],
        "after": [
            ("code", "services/core-api/route/periodical.go (fix) — explicit copy, also in route/v1/system.go (x2)", src("11-after-code.txt"), r"NewIOCountersStat"),
            ("output", "go test ./model/ -v", sp("proof-11.txt"), r"96 bytes|PASS: TestNo|PASS: TestNew"),
        ],
        "after_ref": "e76e678",
    },
})

CARDS.update({
    9: {
        "title": "#9 Network installs and updates always fail at the checksum check",
        "before": [
            ("code", ".github/workflows/release.yml and installer lookup (main)", src("9-before-code.txt"), r"sha256sum \./|grep -F"),
            ("output", "What main's CI writes, and main's installer lookup against it", sp("proof-9-before.txt"), r"\./linux|no output|No checksum published"),
        ],
        "after": [
            ("code", "installer/install.sh + update.sh (fix): match by file name", src("9-after-code.txt"), r"file##|=~"),
            ("output", "bash tests/installer/checksum_lookup_test.sh", sp("proof-9.txt"), r"dot|wrong hash|all checks passed"),
        ],
        "after_ref": "701169b",
    },
})

CARDS.update({
    4: {
        "title": "#4 Every service skips authentication for loopback callers",
        "before": [
            ("code", "Auth skipper on main — any request from 127.0.0.1 is trusted", src("4-before-code.txt"), r"RealIP\(\) =="),
            ("output", "A local process / host-network container with no credentials re-points the login route (main)", sp("proof-4-before.txt"), r"HTTP 201|hijacked"),
        ],
        "after": [
            ("code", "pkg/platform/servicetoken.go (fix) — loopback AND the per-boot service token", src("4-after-code.txt"), r"IsLoopback|ConstantTimeCompare|IsTrustedServiceRequest"),
            ("output", "go test (platform -race, gateway, message-bus)", sp("proof-4.txt"), r"without|wrong|LAN|Rejected|stranger|Strips|PASS: TestTransport"),
        ],
        "after_ref": "810a5c7",
    },
})

CARDS.update({
    8: {
        "title": "#8 Security fixes recorded in MASTER_LOG are missing from the shipping code",
        "before": [
            ("code", "docs/Log-Files/MASTER_LOG.md (main) — logged as done", src("8-before-code.txt"), r"✅"),
            ("output", "Why: merge 0bce40d kept only the first parent's files", src("8-before-out.txt"), r"parents|main: no"),
        ],
        "after": [
            ("code", "docs/Log-Files/MASTER_LOG.md (audit/2026-11) — same rows, re-checked", src("8-after-code.txt"), r"not in shipping code"),
            ("output", "docs/Audit/lost-hardening-8a52955.md", src("8-after-out.txt"), r"38|3$"),
        ],
        "after_ref": "dfc46d8",
    },
})

CSS = """
:root { --bg:#0d1117; --panel:#161b22; --line:#30363d; --ink:#e6edf3; --muted:#8b949e;
  --red:#f85149; --red-bg:rgba(248,81,73,.14); --green:#3fb950; --green-bg:rgba(63,185,80,.14);
  --mono:"DejaVu Sans Mono","Liberation Mono",Menlo,monospace; --sans:"DejaVu Sans","Liberation Sans",Arial,sans-serif; }
* { box-sizing:border-box; }
body { margin:0; background:var(--bg); color:var(--ink); font-family:var(--sans); }
.card { width:1100px; padding:22px 26px 24px; background:var(--bg); }
.banner { display:flex; align-items:center; gap:14px; margin-bottom:6px; }
.badge { font-weight:700; font-size:15px; letter-spacing:.06em; padding:5px 12px; border-radius:6px; }
.before .badge { background:var(--red-bg); color:var(--red); border:1px solid var(--red); }
.after .badge { background:var(--green-bg); color:var(--green); border:1px solid var(--green); }
.ref { font-family:var(--mono); font-size:13px; color:var(--muted); }
h1 { font-size:21px; margin:6px 0 16px; font-weight:600; }
.sec { margin-top:12px; }
.label { font-size:13px; color:var(--muted); margin-bottom:5px; font-family:var(--mono); }
pre { margin:0; background:var(--panel); border:1px solid var(--line); border-radius:8px; padding:10px 12px;
  font-family:var(--mono); font-size:12.5px; line-height:1.5; white-space:pre-wrap; word-break:break-word; }
pre .hl { display:block; margin:0 -12px; padding:0 12px; }
.before pre .hl { background:var(--red-bg); box-shadow:inset 3px 0 0 var(--red); }
.after pre .hl { background:var(--green-bg); box-shadow:inset 3px 0 0 var(--green); }
.note { font-size:14px; line-height:1.5; padding:10px 12px; border-radius:8px; border:1px solid var(--line); }
.before .note { border-color:var(--red); }
.after .note { border-color:var(--green); }
.foot { margin-top:14px; font-size:12px; color:var(--muted); font-family:var(--mono); }
"""


def render_pre(content, hl):
    lines = content.splitlines() or [""]
    out = []
    for line in lines:
        esc = html.escape(line.replace("\t", "    ")) or " "
        if hl and re.search(hl, line):
            out.append(f'<span class="hl">{esc}</span>')
        else:
            out.append(esc + "\n")
    return "".join(out)


def card_html(num, spec, side, stamp):
    sections = []
    for kind, label, content, hl in spec[side]:
        lab = f'<div class="label">{html.escape(label)}</div>' if label else ""
        if kind == "note":
            body = f'<div class="note">{html.escape(content)}</div>'
        else:
            body = f"<pre>{render_pre(content, hl)}</pre>"
        sections.append(f'<div class="sec">{lab}{body}</div>')
    word = "broken" if num in (9, 10, 11) else ("misleading" if num == 8 else "vulnerable")
    badge = f"BEFORE — {word}" if side == "before" else "AFTER — fixed"
    ref = MAIN if side == "before" else f"{FIX} @ {spec['after_ref']}"
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>{CSS}</style></head>
<body><div class="card {side}" id="card">
<div class="banner"><span class="badge">{badge}</span><span class="ref">6dainas/6DAiNAS-OS · {html.escape(ref)}</span></div>
<h1>{html.escape(spec['title'])}</h1>
{''.join(sections)}
<div class="foot">Image rendered {stamp} from command output recorded during the fix session</div>
</div></body></html>"""


def main():
    stamp = sys.argv[1]
    nums = [int(n) for n in sys.argv[2:]] or sorted(CARDS)
    manifest = []
    for n in nums:
        for side in ("before", "after"):
            path = os.path.join(OUT, f"issue-{n}-{side}.html")
            with open(path, "w") as f:
                f.write(card_html(n, CARDS[n], side, stamp))
            manifest.append({"issue": n, "side": side, "html": path})
    with open(os.path.join(OUT, "manifest.json"), "w") as f:
        json.dump(manifest, f)
    print(f"wrote {len(manifest)} cards")


if __name__ == "__main__":
    main()
