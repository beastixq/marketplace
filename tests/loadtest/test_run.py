import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch, call
import snapshot

import run


class ProfileTests(unittest.TestCase):
    def test_calibration_uses_the_declared_stages(self):
        profile = run.read_profile(run.HERE / "profiles/calibration-256.json")

        self.assertEqual(profile["stages"], [
            {"name": "hold_128", "seconds": 60, "target": 128},
            {"name": "ramp_256", "seconds": 10, "target": 256},
            {"name": "hold_256", "seconds": 60, "target": 256},
        ])
        self.assertEqual(profile["minCompleted"], 0)
        self.assertEqual(profile["errorPercent"], 0)

    def test_smoke_profile_returns_to_initial_load(self):
        profile = run.read_profile(run.SMOKE_PROFILE)

        self.assertEqual([stage["target"] for stage in profile["stages"]], [1, 4, 4, 1, 1])
        self.assertEqual(profile["stages"][-1]["name"], "return_to_normal")
        self.assertEqual(profile["minCompleted"], 4)

    def test_rejects_duplicate_phase_names(self):
        profile = {"name": "overload", "stages": [
            {"name": "peak", "seconds": 60, "target": 256},
            {"name": "peak", "seconds": 60, "target": 128},
        ]}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profile.json"
            path.write_text(json.dumps(profile), encoding="utf-8")

            with self.assertRaisesRegex(ValueError, "stage names must be unique"):
                run.read_profile(path)

    def test_stable_profiles_change_only_error_share(self):
        profiles = [run.read_profile(run.HERE / f"profiles/stable-{percent}.json")
                    for percent in (0, 10, 20)]
        self.assertEqual([profile["errorPercent"] for profile in profiles], [0, 10, 20])
        self.assertTrue(all(profile["stages"] == profiles[0]["stages"] for profile in profiles))
        self.assertEqual(profiles[0]["stages"], [
            {"name": "hold_stable", "seconds": 600, "target": 128},
        ])

    def test_rejects_unsupported_error_shares(self):
        profile = {"name": "stable", "stages": [
            {"name": "hold_stable", "seconds": 60, "target": 4},
        ]}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profile.json"
            for invalid in (-1, 5, 30, 101, "10", True):
                with self.subTest(invalid=invalid):
                    path.write_text(json.dumps(dict(profile, errorPercent=invalid)), encoding="utf-8")
                    with self.assertRaisesRegex(ValueError, "errorPercent"):
                        run.read_profile(path)

    def test_rejects_old_profile_syntax(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "profile.json"
            path.write_text('{"name":"calibration","buyers":[128,256]}', encoding="utf-8")

            with self.assertRaisesRegex(ValueError, "unknown profile fields: buyers"):
                run.read_profile(path)


class SnapshotTests(unittest.TestCase):
    def test_restore_applies_pending_migrations_after_restoring_dump(self):
        compose = ["docker", "compose"]
        env = {"DATABASE_URL": "test-dsn"}
        with tempfile.TemporaryDirectory() as directory:
            dump = Path(directory) / "data.dump"
            dump.write_bytes(b"snapshot")
            with patch.object(snapshot, "start_database", return_value=env), \
                    patch.object(snapshot.stand, "command") as command, \
                    patch.object(snapshot, "fixture_sizes", return_value=(512, 2000)):
                result = snapshot.restore(compose, dump)

        self.assertEqual(command.call_count, 2)
        self.assertIn("pg_restore", command.call_args_list[0].args[0])
        self.assertEqual(command.call_args_list[1], call(["make", "migrate"], env=env))
        self.assertEqual(result.buyers, 512)
