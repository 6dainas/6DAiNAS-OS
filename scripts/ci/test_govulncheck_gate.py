#!/usr/bin/env python3
"""Tests for govulncheck-gate.py. Run: python3 scripts/ci/test_govulncheck_gate.py"""

import json
import os
import stat
import subprocess
import sys
import tempfile
import textwrap
import unittest

GATE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "govulncheck-gate.py")


def finding(osv, module, function=None, fixed="v9.9.9"):
    frame = {"module": module, "version": "v1.0.0", "package": module + "/pkg"}
    if function:
        frame["function"] = function
    return {"finding": {"osv": osv, "fixed_version": fixed, "trace": [frame]}}


class GateTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.root = self.dir.name
        os.mkdir(os.path.join(self.root, "mod"))
        self.fake = os.path.join(self.root, "govulncheck")
        self.output = os.path.join(self.root, "output.json")
        with open(self.fake, "w", encoding="utf-8") as handle:
            handle.write(f"#!/bin/sh\ncat '{self.output}'\n")
        os.chmod(self.fake, os.stat(self.fake).st_mode | stat.S_IEXEC)
        self.baseline = os.path.join(self.root, "baseline.txt")

    def tearDown(self):
        self.dir.cleanup()

    def run_gate(self, messages, baseline=""):
        # govulncheck prints a stream of indented JSON objects, not JSON lines.
        with open(self.output, "w", encoding="utf-8") as handle:
            handle.write("\n".join(json.dumps(m, indent=2) for m in messages))
        with open(self.baseline, "w", encoding="utf-8") as handle:
            handle.write(textwrap.dedent(baseline))
        return subprocess.run(
            [sys.executable, GATE, "--govulncheck", self.fake, "--baseline", self.baseline, "mod"],
            cwd=self.root, capture_output=True, text=True, check=False)

    def test_passes_without_findings(self):
        result = self.run_gate([{"config": {}}])
        self.assertEqual(result.returncode, 0, result.stdout)

    def test_fails_on_new_reachable_finding(self):
        result = self.run_gate([finding("GO-2026-0001", "example.com/a", "F")])
        self.assertEqual(result.returncode, 1)
        self.assertIn("NEW   GO-2026-0001", result.stdout)

    def test_ignores_unreachable_findings(self):
        result = self.run_gate([finding("GO-2026-0001", "example.com/a")])
        self.assertEqual(result.returncode, 0, result.stdout)

    def test_baselined_finding_passes_and_stale_entries_are_reported(self):
        result = self.run_gate(
            [finding("GO-2026-0001", "example.com/a", "F")],
            "# comment\nmod GO-2026-0001  # reason\nmod GO-2026-0002  # fixed since\n")
        self.assertEqual(result.returncode, 0, result.stdout)
        self.assertIn("STALE GO-2026-0002", result.stdout)

    def test_stdlib_findings_can_never_be_baselined(self):
        result = self.run_gate(
            [finding("GO-2026-0003", "stdlib", "net/http.Serve")],
            "mod GO-2026-0003  # trying to hide it\n")
        self.assertEqual(result.returncode, 1)
        self.assertIn("standard library", result.stdout)

    def test_baseline_entries_are_per_module(self):
        result = self.run_gate(
            [finding("GO-2026-0001", "example.com/a", "F")],
            "other GO-2026-0001  # reason\n")
        self.assertEqual(result.returncode, 1)

    def test_rejects_malformed_baseline(self):
        result = self.run_gate([], "mod not-an-id\n")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("expected", result.stderr)


if __name__ == "__main__":
    unittest.main()
