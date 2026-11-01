#!/usr/bin/env python3
"""Turn a subagent's proof folder into evidence images + a completion report.

Usage: publish_issue.py <proof-dir> <group-branch> [--render-only]

<proof-dir> holds before-code.txt, before.txt, after-code.txt, after.txt,
report.md and meta.json (see the subagent brief). This script:
  1. renders before/after cards (PNG) and a GIF using the P0 card style,
  2. copies them into the audit/evidence worktree (caller commits/pushes),
  3. writes <proof-dir>/comment.md, the completion report to post.
"""
import json, os, subprocess, sys

OLD_SP = "/tmp/claude-0/-home-user/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad"
sys.path.insert(0, os.path.join(OLD_SP, "evidence"))
import build_cards as bc  # reuse CSS + render_pre

EVIDENCE_WT = os.path.join(OLD_SP, "evidence-wt")
REPO = "6dainas/6DAiNAS-OS"


def read(p, default=""):
    try:
        with open(p) as f:
            return f.read().rstrip("\n")
    except FileNotFoundError:
        return default


def labels(n):
    out = subprocess.run(["gh", "api", f"repos/{REPO}/issues/{n}", "--jq", "[.labels[].name]|join(\",\")"],
                         capture_output=True, text=True).stdout.strip()
    return out.split(",")


def tidy(text, max_lines=40):
    """Shorten scratch paths and keep long outputs readable in an image."""
    import re
    text = re.sub(r"/tmp/claude-0/[^\s]*?/(services|apps|pkg|installer|scripts|tests)/", r"\1/", text)
    text = re.sub(r"/usr/local/go[^\s]*/src/", "$GOROOT/src/", text)
    lines = text.splitlines()
    if len(lines) <= max_lines:
        return text
    keep = re.compile(r"FAIL|PASS|ok |WARNING|fatal|panic|deadlock|DEADLOCK|Error|error|EXECUTED|^\$|^#|→|->|exit=|✓|×|OK :-\)|UNSAFE|^== |socket |publish over|after stop")
    picked = [l for l in lines if keep.search(l)]
    if len(picked) > max_lines:
        picked = picked[:max_lines]
    dropped = len(lines) - len(picked)
    return "\n".join(picked) + f"\n… ({dropped} lines of detail omitted; full output is in the report)"


def code_section(text):
    lines = text.splitlines()
    if lines and not lines[0].startswith((" ", "\t")) and len(lines) > 1:
        return lines[0].lstrip("/# ").strip(), "\n".join(lines[1:])
    return "", text


def card(n, meta, side, stamp, word):
    d = meta["_dir"]
    if side == "before":
        lab, code = code_section(read(os.path.join(d, "before-code.txt")))
        sections = [("code", lab or "Code on main", code, None),
                    ("output", "Reproduction on main", read(os.path.join(d, "before.txt")),
                     r"FAIL|panic|DATA RACE|fatal|EXECUTED|vulnerable|deadlock|DEADLOCK|leak|error|Error|HTTP 2\d\d|not set|missing")]
        ref = "main @ 91e4e1a"
        badge = f"BEFORE — {word}"
    else:
        lab, code = code_section(read(os.path.join(d, "after-code.txt")))
        sections = [("code", lab or "The fix", code, None),
                    ("output", "Tests and checks after the fix", read(os.path.join(d, "after.txt")),
                     r"PASS|^ok |OK|passed|✓")]
        ref = f"{meta['_branch']} @ {meta['commit'][:7]}"
        badge = "AFTER — fixed" if meta.get("status") == "done" else "AFTER — partly fixed"
    secs = []
    for kind, label, content, hl in sections:
        if not content:
            continue
        lab_html = f'<div class="label">{bc.html.escape(label)}</div>'
        secs.append(f'<div class="sec">{lab_html}<pre>{bc.render_pre(tidy(content), hl)}</pre></div>')
    title = f"#{n} {meta.get('title', '')}"
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>{bc.CSS}</style></head>
<body><div class="card {side}" id="card">
<div class="banner"><span class="badge">{bc.html.escape(badge)}</span><span class="ref">{REPO} · {bc.html.escape(ref)}</span></div>
<h1>{bc.html.escape(title)}</h1>
{''.join(secs)}
<div class="foot">Image rendered {stamp} from command output recorded during the fix session</div>
</div></body></html>"""


def main():
    d, branch = sys.argv[1], sys.argv[2]
    meta = json.load(open(os.path.join(d, "meta.json")))
    n = int(meta["issue"])
    meta["_dir"], meta["_branch"] = d, branch
    word = "vulnerable" if "security" in labels(n) else "broken"
    stamp = subprocess.run(["bash", "-c", "echo \"$(date -u +'%Y-%m-%d %H:%M UTC') / $(TZ=Asia/Kolkata date +'%H:%M IST')\""],
                           capture_output=True, text=True).stdout.strip()
    html_dir = os.path.join(d, "html"); os.makedirs(html_dir, exist_ok=True)
    manifest = []
    for side in ("before", "after"):
        p = os.path.join(html_dir, f"issue-{n}-{side}.html")
        open(p, "w").write(card(n, meta, side, stamp, word))
        manifest.append({"issue": n, "side": side, "html": p})
    json.dump(manifest, open(os.path.join(html_dir, "manifest.json"), "w"))
    png = os.path.join(d, "png"); os.makedirs(png, exist_ok=True)
    subprocess.run(["node", os.path.join(OLD_SP, "evidence", "shoot.cjs"), os.path.join(html_dir, "manifest.json"), png], check=True)
    subprocess.run(["python3", os.path.join(OLD_SP, "evidence", "make_gifs.py"), png, str(n)], check=True, capture_output=True)
    dest = os.path.join(EVIDENCE_WT, f"issue-{n}"); os.makedirs(dest, exist_ok=True)
    for src, dst in ((f"issue-{n}-before.png", "before.png"), (f"issue-{n}-after.png", "after.png"), (f"issue-{n}-before-after.gif", "before-after.gif")):
        subprocess.run(["cp", os.path.join(png, src), os.path.join(dest, dst)], check=True)
    print(f"#{n}: evidence rendered ({meta.get('status')})")


if __name__ == "__main__":
    main()
