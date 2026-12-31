#!/usr/bin/env python3
"""Fail when a Go module's test coverage drops below its minimum (#56).

    coverage-gate.py --minimums .github/coverage-minimums.txt <dir>

<dir> holds one cover profile per module, named after the module with "/"
replaced by "_", as written by `go test -coverprofile`. Generated code (any
codegen directory) is not counted. Each line of the minimums file is
"<module> <percent>". When coverage has grown well past a minimum, raise it.
"""
import argparse
import pathlib
import re
import sys

BLOCK = re.compile(r"^(?P<file>.+?):\S+ (?P<statements>\d+) (?P<count>\d+)$")


def coverage(profile):
    """Percentage of statements run at least once."""
    blocks = {}
    for line in profile.splitlines():
        match = BLOCK.match(line)
        if not match or "/codegen/" in match["file"]:
            continue
        position = line.rsplit(" ", 2)[0]
        run = int(match["count"]) > 0 or blocks.get(position, (0, False))[1]
        blocks[position] = (int(match["statements"]), run)
    total = sum(n for n, _ in blocks.values())
    return 100 * sum(n for n, run in blocks.values() if run) / total if total else 0.0


def read_minimums(text):
    minimums = {}
    for line in text.splitlines():
        line = line.split("#", 1)[0].strip()
        if line:
            module, percent = line.split()
            minimums[module] = float(percent)
    return minimums


def main(argv=None):
    parser = argparse.ArgumentParser()
    parser.add_argument("--minimums", required=True, type=pathlib.Path)
    parser.add_argument("directory", type=pathlib.Path)
    args = parser.parse_args(argv)

    failed = False
    for module, minimum in read_minimums(args.minimums.read_text()).items():
        profile = args.directory / module.replace("/", "_")
        if not profile.is_file():
            print(f"FAIL {module}: no coverage profile")
            failed = True
            continue
        percent = coverage(profile.read_text())
        ok = percent >= minimum
        failed |= not ok
        print(f"{'ok  ' if ok else 'FAIL'} {module}: {percent:.1f}% (minimum {minimum:g}%)")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
