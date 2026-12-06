"""Tests of the conformance harness's own logic (no stack needed).

python3 -I -m unittest discover -s tests/conformance -p 'test_*.py'
"""

import json
import os
import unittest

import conformance
import regressions

HERE = os.path.dirname(os.path.abspath(__file__))


def mod(plan, module, result="PASSED", problems=(), **extra):
    return {"plan": plan, "module": module, "result": result, "status": "FINISHED", "problems": list(problems),
            "failures": [], **extra}


class Regressions(unittest.TestCase):
    def test_passing_module_that_now_fails_is_reported(self):
        found = regressions.regressions([mod("p", "a")], [mod("p", "a", "FAILED", ["FAILED (status FINISHED)"])])
        self.assertEqual([("p", "a", "FAILED", ["FAILED (status FINISHED)"])], found)

    def test_module_that_failed_before_is_not_a_regression(self):
        self.assertEqual([], regressions.regressions([mod("p", "a", "FAILED", ["x"])], [mod("p", "a", "FAILED", ["x"])]))

    def test_expected_failure_before_is_not_a_regression(self):
        before = mod("p", "a", "FAILED", expected_failure="G1")
        self.assertEqual([], regressions.regressions([before], [mod("p", "a", "FAILED", ["x"])]))

    def test_module_newly_listed_as_expected_failure_is_reported(self):
        found = regressions.regressions([mod("p", "a")], [mod("p", "a", "FAILED", expected_failure="G1")])
        self.assertEqual([("p", "a", "FAILED", [])], found)

    def test_module_missing_from_a_plan_that_ran_is_reported(self):
        found = regressions.regressions([mod("p", "a")], [mod("p", "(plan)", "ERROR", ["refused"])])
        self.assertEqual([("p", "a", "did not run", [])], found)

    def test_plan_dropped_from_plans_json_is_not_reported(self):
        self.assertEqual([], regressions.regressions([mod("old", "a")], [mod("p", "b")]))

    def test_no_current_results_reports_every_passing_module(self):
        self.assertEqual(2, len(regressions.regressions([mod("p", "a"), mod("q", "b")], [])))

    def test_report_lists_each_regression(self):
        text = regressions.report([("p", "a", "FAILED", ["boom"])], "https://run/2", "https://run/1")
        self.assertIn("| `p` | `a` | FAILED |", text)
        self.assertIn("- boom", text)
        self.assertIn("https://run/1", text)


class Verdict(unittest.TestCase):
    expected = [{"plan": "p", "gap": "G1", "ticket": "t", "reason": "r", "modules": ["a"]}]

    def test_listed_failed_module_is_excused(self):
        r = mod("p", "a", "FAILED", warnings=[{"src": "W", "msg": "m"}])
        conformance.verdict([r], [], self.expected)
        self.assertEqual([], r["problems"])
        self.assertEqual("G1", r["expected_failure"])

    def test_unlisted_failed_module_fails_the_run(self):
        r = mod("p", "b", "FAILED", warnings=[])
        conformance.verdict([r], [], self.expected)
        self.assertTrue(r["problems"])

    def test_listed_module_that_passes_is_flagged(self):
        r = mod("p", "a", "PASSED", warnings=[])
        conformance.verdict([r], [], self.expected)
        self.assertEqual("G1", r["unexpected_pass"])

    def test_listed_module_that_times_out_still_fails(self):
        r = mod("p", "a", "TIMEOUT", warnings=[])
        conformance.verdict([r], [], self.expected)
        self.assertTrue(r["problems"])


class Files(unittest.TestCase):
    def test_expected_failures_name_plans_that_run(self):
        with open(os.path.join(HERE, "plans.json")) as f:
            labels = {p["label"] for p in json.load(f)}
        with open(os.path.join(HERE, "expected-failures.json")) as f:
            entries = json.load(f)
        seen = set()
        for e in entries:
            self.assertIn(e["plan"], labels)
            for k in ("gap", "ticket", "reason"):
                self.assertTrue(e[k].strip(), k)
            for m in e["modules"]:
                self.assertNotIn((e["plan"], m), seen, m)
                seen.add((e["plan"], m))

    def test_plan_configs_exist(self):
        with open(os.path.join(HERE, "plans.json")) as f:
            for p in json.load(f):
                self.assertTrue(os.path.exists(os.path.join(HERE, p["config_file"])), p["config_file"])


if __name__ == "__main__":
    unittest.main()
