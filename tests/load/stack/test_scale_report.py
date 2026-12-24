"""Tests for scale_report.py (TST-030 test 2): the report is built from the
run's files, and a regression beyond the tolerance is reported while a wobble,
another SCALE and a missing baseline are not.

  python3 -I -m unittest discover -s tests/load/stack -p 'test_*.py'
"""

import contextlib
import io
import json
import os
import tempfile
import unittest

import scale_report as sr


def write(directory, name, body):
    with open(os.path.join(directory, name), "w") as f:
        f.write(body if isinstance(body, str) else json.dumps(body))


def read_json(path):
    with open(path) as f:
        return json.load(f)


def read_text(path):
    with open(path) as f:
        return f.read()


def results(login_p95=100.0, purge_s=60.0, users_table=1 << 30, hot=(1000, 990), scale=1000000):
    d = tempfile.mkdtemp()
    write(d, "seed.env", f"SCALE={scale}\nOTHER_USERS=100000\nTOKENS_PER_USER=20\nSESSIONS_PER_USER=5\nEVENTS_PER_USER=5\nSEED_SECONDS=10\n")
    write(d, "auth_load.json", {"metrics": {"http_req_duration{name:login}": {"p(95)": login_p95, "thresholds": {"p(95)<400": login_p95 >= 400}}}})
    write(d, "pdp_ghz.log", "p95 2933 us, non-OK responses: 0\nPASS\n")
    write(d, "purge.json", {"deleted": 1000, "seconds": purge_s})
    write(d, "sizes.json", {"tables": {"users": {"rows": 10, "table_bytes": users_table, "index_bytes": 2 << 30}},
                            "users_hot": {"updates": hot[0], "hot_updates": hot[1]}, "database_bytes": 5 << 30})
    sr.build(d)
    return d


def compare(prev, cur):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        sr.compare(prev, cur, "https://run/2", "https://run/1")
    return out.getvalue()


class ScaleReportTest(unittest.TestCase):
    def test_build_reads_every_source(self):
        report = read_json(os.path.join(results(login_p95=450.0), "report.json"))
        m = report["metrics"]
        self.assertEqual(m["login_p95_ms"]["value"], 450.0)
        self.assertEqual(m["pdp_authorize_p95_ms"]["value"], 2.933)
        self.assertEqual(m["purge_seconds"]["value"], 60.0)
        self.assertEqual(m["users_hot_ratio"]["value"], 0.99)
        self.assertEqual(m["size_users_indexes"]["value"], 2 << 30)
        self.assertEqual(report["thresholds_crossed"], ["auth_load: `http_req_duration{name:login}` `p(95)<400`"])

    def test_within_tolerance_is_not_a_regression(self):
        self.assertEqual(compare(results(), results(login_p95=120.0, purge_s=80.0, users_table=(1 << 30) + (50 << 20))), "")

    def test_each_kind_of_regression(self):
        out = compare(results(), results(login_p95=140.0, purge_s=100.0, users_table=2 << 30, hot=(1000, 900)))
        for label in ("Password login p95", "Refresh-token purge", "users table", "HOT-update ratio"):
            self.assertIn(label, out)

    def test_a_small_absolute_change_is_not_a_regression(self):
        prev, cur = results(login_p95=2.0), results(login_p95=4.0)  # +100 %, +2 ms
        self.assertEqual(compare(prev, cur), "")

    def test_another_scale_or_no_baseline_compares_nothing(self):
        self.assertEqual(compare(results(), results(login_p95=900.0, scale=100000)), "")
        self.assertEqual(compare("-", results()), "")

    def test_compare_writes_the_table_even_without_a_regression(self):
        cur = results()
        compare(results(), cur)
        self.assertIn("| Password login p95 |", read_text(os.path.join(cur, "compare.md")))


if __name__ == "__main__":
    unittest.main()


class RefreshBurstTest(unittest.TestCase):
    """The scale refresh is a burst then a paced rate: both are reported, and a
    baseline from before the split (no burst metric) compares only the rest."""

    def test_burst_is_reported_and_a_baseline_without_it_skips_it(self):
        prev, cur = results(), results()
        write(cur, "oauth_load.json", {"metrics": {
            "http_req_duration{name:refresh}": {"p(95)": 80.0},
            "http_req_duration{name:refresh_burst}": {"p(95)": 900.0}}})
        sr.build(cur)
        m = read_json(os.path.join(cur, "report.json"))["metrics"]
        self.assertEqual(m["refresh_p95_ms"]["value"], 80.0)
        self.assertEqual(m["refresh_burst_p95_ms"]["value"], 900.0)
        self.assertEqual(compare(prev, cur), "")
        self.assertNotIn("Refresh burst", read_text(os.path.join(cur, "compare.md")))
