#!/usr/bin/env python3
import importlib.util
import pathlib
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("gate", pathlib.Path(__file__).with_name("coverage-gate.py"))
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)

PROFILE = """mode: atomic
example.com/m/a.go:1.2,3.4 3 7
example.com/m/a.go:5.2,6.4 1 0
example.com/m/codegen/api.go:1.2,900.4 500 0
"""


class CoverageGateTest(unittest.TestCase):
    def test_generated_code_is_not_counted(self):
        self.assertEqual(gate.coverage(PROFILE), 75)

    def test_a_block_listed_twice_counts_once(self):
        self.assertEqual(gate.coverage(PROFILE + "example.com/m/a.go:5.2,6.4 1 1\n"), 100)

    def test_exit_code(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = pathlib.Path(tmp)
            (tmp / "services_m").write_text(PROFILE)
            for minimums, want in [("services/m 75 # ok", 0), ("services/m 76", 1), ("services/other 0", 1)]:
                (tmp / "min.txt").write_text(minimums)
                self.assertEqual(gate.main(["--minimums", str(tmp / "min.txt"), str(tmp)]), want, minimums)


if __name__ == "__main__":
    unittest.main()
