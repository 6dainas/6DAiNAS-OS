#!/usr/bin/env python3
"""Run govulncheck on each Go module and fail on findings that are not baselined.

Usage:
    python3 scripts/ci/govulncheck-gate.py [--baseline FILE] [--govulncheck BIN] MODULE_DIR...

Only symbol-level findings count (vulnerable code that is actually reachable),
the same set govulncheck's own text mode reports as "Your code is affected".

The baseline file lists reviewed findings that cannot be fixed yet, one per
line, as "<module dir> <OSV id>" followed by an optional "# reason" comment.
The gate fails when:
  * a reachable finding is not in the baseline (a new vulnerability), or
  * a finding is in the Go standard library (fix it by updating the toolchain;
    standard-library findings may never be baselined).
Baseline entries that no longer match are reported so they can be removed.
"""

import argparse
import json
import os
import subprocess
import sys
from collections import defaultdict


def parse_baseline(path):
    baseline = defaultdict(set)
    if not path:
        return baseline
    with open(path, encoding="utf-8") as handle:
        for number, raw in enumerate(handle, 1):
            line = raw.split("#", 1)[0].strip()
            if not line:
                continue
            parts = line.split()
            if len(parts) != 2 or not parts[1].startswith("GO-"):
                sys.exit(f"{path}:{number}: expected '<module dir> <GO-YYYY-NNNN>'")
            baseline[parts[0].rstrip("/")].add(parts[1])
    return baseline


def iter_json_stream(text):
    decoder = json.JSONDecoder()
    index = 0
    while True:
        while index < len(text) and text[index].isspace():
            index += 1
        if index >= len(text):
            return
        obj, index = decoder.raw_decode(text, index)
        yield obj


def reachable_findings(module_dir, govulncheck):
    """Return {osv_id: (dependency module, found version, fixed version)}."""
    proc = subprocess.run(
        [govulncheck, "-format", "json", "./..."],
        cwd=module_dir,
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        sys.stderr.write(proc.stderr)
        sys.exit(f"govulncheck failed in {module_dir} (exit {proc.returncode})")
    findings = {}
    for message in iter_json_stream(proc.stdout):
        finding = message.get("finding")
        if not finding:
            continue
        trace = finding.get("trace") or []
        if not trace or not trace[0].get("function"):
            continue  # imported or required, but not called
        frame = trace[0]
        findings[finding["osv"]] = (
            frame.get("module", "?"),
            frame.get("version", "?"),
            finding.get("fixed_version", "none"),
        )
    return findings


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--baseline", default=".github/govulncheck-baseline.txt")
    parser.add_argument("--govulncheck", default=os.environ.get("GOVULNCHECK", "govulncheck"))
    parser.add_argument("modules", nargs="+")
    args = parser.parse_args()

    baseline = parse_baseline(args.baseline)
    failed = False
    for module_dir in args.modules:
        module_dir = module_dir.rstrip("/")
        findings = reachable_findings(module_dir, args.govulncheck)
        allowed = baseline.get(module_dir, set())
        new = sorted(i for i in findings if i not in allowed or findings[i][0] == "stdlib")
        stale = sorted(allowed - set(findings))
        print(f"== {module_dir}: {len(findings)} reachable, {len(findings) - len(new)} baselined, {len(new)} new")
        for osv in new:
            module, version, fixed = findings[osv]
            reason = "standard library: update the Go toolchain" if module == "stdlib" else "not in baseline"
            print(f"   NEW   {osv}  {module}@{version}  fixed in {fixed}  ({reason})")
        for osv in stale:
            print(f"   STALE {osv}  no longer found; remove it from {args.baseline}")
        failed = failed or bool(new)
    if failed:
        print("\ngovulncheck gate FAILED: fix the findings above or, if no fix exists yet,"
              f" review them and add them to {args.baseline} with a reason.")
        return 1
    print("\ngovulncheck gate passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
