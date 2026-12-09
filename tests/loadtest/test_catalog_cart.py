import os
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

import run
import report


def profile(*targets, seconds=60):
    return {"name": "test", "stages": [
        {"name": f"hold_{i}", "seconds": seconds, "target": target}
        for i, target in enumerate(targets)
    ], "minCompleted": 0, "errorPercent": 0}


class CatalogCartProfileTests(unittest.TestCase):
    def test_duration_is_limited_to_five_minutes(self):
        run.validate_catalog_cart_profile(profile(20, 20, seconds=150), "mixed")
        with self.assertRaisesRegex(ValueError, "300"):
            run.validate_catalog_cart_profile(profile(20, 20, seconds=151), "mixed")

    def test_diagnostic_steps_do_not_require_80_accounts(self):
        run.validate_catalog_cart_profile(profile(5, 10, 20, 40, 80), "catalog-read")
        self.assertEqual(run.required_buyers(profile(5, 10, 20, 40, 80), "catalog-read"), 0)
        self.assertEqual(run.required_buyers(profile(20, 20), "mixed"), 4)
        with self.assertRaises(ValueError):
            run.validate_catalog_cart_profile(profile(20, 40), "cart-write")

    def test_supplied_profiles_fit_the_duration_limit(self):
        for name, modes in (("catalog-cart-stable", run.CATALOG_CART_MODES),
                            ("catalog-steps", ("catalog-read",)),
                            ("catalog-cart-smoke", run.CATALOG_CART_MODES)):
            declared = run.read_profile(run.HERE / "profiles" / f"{name}.json")
            for mode in modes:
                run.validate_catalog_cart_profile(declared, mode)
        stable = run.read_profile(run.HERE / "profiles/catalog-cart-stable.json")
        self.assertEqual([stage["seconds"] for stage in stable["stages"]], [60, 240])
        steps = run.read_profile(run.HERE / "profiles/catalog-steps.json")
        self.assertEqual(sum(stage["seconds"] for stage in steps["stages"]), 300)


class RoutingTests(unittest.TestCase):
    def test_counts_only_measurement_window_and_tracks_all_attempts(self):
        with TemporaryDirectory() as temp:
            directory = Path(temp)
            (directory / "upstreams.json").write_text('{"172.20.0.2:8080":"api","172.20.0.3:8080":"api-read-1"}')
            (directory / "nginx.log").write_text(
                '2026-01-01T00:00:01Z client [time] "GET /api/v2/products" 200 upstream=172.20.0.3:8080 upstream_status=200\n'
                '2026-01-01T00:00:05Z client [time] "GET /api/v2/products" 200 upstream=172.20.0.2:8080 upstream_status=200\n'
                '2026-01-01T00:00:06Z client [time] "POST /api/v2/users/me/cart/items" 201 upstream=172.20.0.2:8080 upstream_status=201\n'
                '2026-01-01T00:00:07Z client [time] "GET /api/v2/products" 200 upstream=172.20.0.3:8080, 172.20.0.2:8080 upstream_status=502, 200\n'
                '2026-01-01T00:00:08Z client [time] "DELETE /api/v2/users/me/cart/items/1" 502 upstream=- upstream_status=-\n'
            )
            result = report.routing_stats(directory, 1767225600, 5, 9)
        self.assertEqual(result["reads"], {"api": 2})
        self.assertEqual(result["writes"], {"api": 1, "unrouted": 1})
        self.assertEqual(result["read_attempts"], {"api": 2, "api-read-1": 1})
        self.assertEqual(result["retried_requests"], 1)

class HostReadinessTests(unittest.TestCase):
    def test_readiness_checks_each_cpu_memory_and_swap(self):
        before = {"memory_kib": 5 * 1024**2, "swap": [10, 20],
                  "cpu_ticks": {str(i): [1000, 900] for i in run.PROXY_HOST_CPUS}}
        after = {"memory_kib": 4 * 1024**2, "swap": [10, 20],
                 "cpu_ticks": {str(i): [1100, 991] for i in run.PROXY_HOST_CPUS}}
        self.assertTrue(run.host_readiness(before, after)["passed"])
        after["cpu_ticks"]["15"] = [1100, 989]
        self.assertFalse(run.host_readiness(before, after)["passed"])
        after["cpu_ticks"]["15"] = [1100, 991]
        after["cpu_ticks"]["1"] = [1100, 989]
        self.assertTrue(run.host_readiness(before, after)["passed"])
        after["cpu_ticks"]["1"] = [1100, 984]
        self.assertFalse(run.host_readiness(before, after)["passed"])
        after["cpu_ticks"]["1"] = [1100, 991]
        allowed_pages = 1024**2 // os.sysconf("SC_PAGE_SIZE")
        after["swap"] = [10 + allowed_pages, 20]
        self.assertTrue(run.host_readiness(before, after)["passed"])
        after["swap"] = [11 + allowed_pages, 20]
        self.assertFalse(run.host_readiness(before, after)["passed"])
        after["swap"] = [10, 21]
        self.assertFalse(run.host_readiness(before, after)["passed"])
        after["swap"] = before["swap"]
        after["memory_kib"] -= 1
        self.assertFalse(run.host_readiness(before, after)["passed"])
