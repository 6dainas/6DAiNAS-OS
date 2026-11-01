#!/usr/bin/env python3
"""Compose the completion report for one issue from a subagent proof folder.

Usage: compose_comment.py <proof-dir> <branch> <evidence-sha>  -> writes <proof-dir>/comment.md
"""
import json, os, subprocess, sys

REPO_URL = "https://github.com/6dainas/6DAiNAS-OS"
OLD_SP = "/tmp/claude-0/-home-user/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad"


def read(p):
    try:
        return open(p).read().rstrip("\n")
    except FileNotFoundError:
        return ""


def clip(text, max_lines=60):
    lines = text.splitlines()
    if len(lines) <= max_lines:
        return text
    return "\n".join(lines[:max_lines]) + f"\n… ({len(lines) - max_lines} more lines)"


d, branch, ev_sha = sys.argv[1:4]
meta = json.load(open(os.path.join(d, "meta.json")))
n, status, sha = int(meta["issue"]), meta.get("status", "done"), meta["commit"]
now_utc = subprocess.run(["date", "-u", "+%Y-%m-%d %H:%M:%S UTC"], capture_output=True, text=True).stdout.strip()
now_ist = subprocess.run(["bash", "-c", "TZ=Asia/Kolkata date '+%Y-%m-%d %H:%M:%S IST'"], capture_output=True, text=True).stdout.strip()
evidence = subprocess.run([os.path.join(OLD_SP, "evidence_comment.sh"), str(n), ev_sha], capture_output=True, text=True).stdout
_labels = subprocess.run(["gh", "api", f"repos/6dainas/6DAiNAS-OS/issues/{n}", "--jq", "[.labels[].name]|join(\",\")"],
                         capture_output=True, text=True).stdout.strip().split(",")
_word = "vulnerable" if "security" in _labels else "broken"
_after = "fixed" if status == "done" else "partly fixed"
evidence = (evidence
            .replace("**Before — vulnerable (`main` @ `0bce40d`)**", f"**Before — {_word} (`main` @ `91e4e1a`)**")
            .replace("**After — fixed (`fix/audit-p0`)**", f"**After — {_after} (`{branch}` @ `{sha[:7]}`)**"))

if status == "done":
    head = "## ✅ Fixed — completion report"
    status_cell = "Completed (fix committed and pushed)"
else:
    head = "## 🟡 Partly fixed — progress report"
    status_cell = "**Partial**: the parts that can be verified here are done; see what remains below. The issue stays open."

body = f"""{head}

| | |
|---|---|
| **Status** | {status_cell} |
| **Reported at** | {now_utc} · {now_ist} |
| **Commit** | [`{sha[:7]}`]({REPO_URL}/commit/{sha}) (committed {meta.get('committed_at', '')}) |
| **Branch** | [`{branch}`]({REPO_URL}/tree/{branch}). Ships to users once merged into `main` and released. |

{read(os.path.join(d, 'report.md'))}

### Raw output
<details><summary>Before (on <code>main</code>)</summary>

```
{clip(read(os.path.join(d, 'before.txt')))}
```
</details>

<details><summary>After (this fix)</summary>

```
{clip(read(os.path.join(d, 'after.txt')))}
```
</details>

{evidence}
<sub>Engineering was done by a Claude subagent working on the P1 batch; the coordinating session reviewed the commit and test output before posting this report.</sub>
"""
open(os.path.join(d, "comment.md"), "w").write(body)
print(f"#{n}: comment.md written ({status}, {len(body)} chars)")
