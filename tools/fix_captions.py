import json, re, subprocess, sys
R = "repos/6dainas/6DAiNAS-OS"
def gh(*a, inp=None):
    return subprocess.run(["gh", "api", *a], capture_output=True, text=True, input=inp, check=True).stdout
for pair in sys.argv[1:]:
    n, cid = pair.split(":")
    body = json.loads(gh(f"{R}/issues/comments/{cid}"))["body"]
    labels = [l["name"] for l in json.loads(gh(f"{R}/issues/{n}"))["labels"]]
    branch = re.search(r"\*\*Branch\*\* \| \[`([^`]+)`\]", body).group(1)
    sha = re.search(r"\*\*Commit\*\* \| \[`([0-9a-f]{7})`\]", body).group(1)
    after = "fixed" if body.startswith("## ✅") else "partly fixed"
    word = "vulnerable" if "security" in labels else "broken"
    new = (body.replace("**Before — vulnerable (`main` @ `0bce40d`)**", f"**Before — {word} (`main` @ `91e4e1a`)**")
               .replace("**After — fixed (`fix/audit-p0`)**", f"**After — {after} (`{branch}` @ `{sha}`)**"))
    if new == body:
        print(f"#{n}: unchanged"); continue
    gh("-X", "PATCH", f"{R}/issues/comments/{cid}", "--input", "-", inp=json.dumps({"body": new}))
    print(f"#{n}: Before — {word} (main @ 91e4e1a) / After — {after} ({branch} @ {sha})")
