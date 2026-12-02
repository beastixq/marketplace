from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import snapshot


class SnapshotPrepareTests(unittest.TestCase):
    def test_uses_current_bulk_seed_profile(self):
        with TemporaryDirectory() as directory:
            destination = Path(directory) / "fixtures.dump"
            with patch.object(snapshot, "start_database", return_value={}), \
                    patch.object(snapshot.stand, "command") as command, \
                    patch.object(snapshot, "query", return_value=["1000", "2000", "15000", "2800"]), \
                    patch.object(snapshot.stand, "start_api", return_value="http://localhost"), \
                    patch.object(snapshot, "prepare_buyer"), \
                    patch.object(snapshot, "fixture_sizes", return_value=(1, 2000)):
                snapshot.prepare(["docker", "compose"], destination, 1)

            self.assertIn("-profile", command.call_args_list[0].args[0])
            self.assertIn("bulk", command.call_args_list[0].args[0])
            self.assertTrue(destination.is_file())
