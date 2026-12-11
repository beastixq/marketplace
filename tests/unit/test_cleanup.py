import hashlib
import json
import os
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import MagicMock, patch

from tests.e2e import data


class CleanupTests(unittest.TestCase):
    def test_exact_v2_keys_come_only_from_confirmed_receipt_and_product_rows(self):
        dsn_digest = hashlib.sha256(b"test-dsn").hexdigest()
        checkout_key = "1a9e5e2a-5e23-4ce0-a086-08971e09ca41"
        receipt_digest = hashlib.sha256(f"41:{checkout_key}".encode()).hexdigest()
        keys = data.owned_cache_keys(f"40\nCACHE_PRODUCT=9:2\nCACHE_RECEIPT=41:{checkout_key.upper()}\n", "test-dsn")
        self.assertEqual(keys, [f"v2:products:{dsn_digest}:9:1", f"v2:products:{dsn_digest}:9:2",
                                f"v2:checkout:{receipt_digest}"])

    def test_cache_cleanup_can_retry_after_postgres_rows_have_been_deleted(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, DATABASE_URL="test-dsn"):
            path = Path(directory) / "fixture.json"
            path.write_text(json.dumps({"cleaned": False, "ids": {"product_id": 666}}))
            sql = SimpleNamespace(returncode=0, stdout="CACHE_PRODUCT=9:1\n", stderr="")
            connection = MagicMock()
            redis = connection.__enter__.return_value
            redis.recv.return_value = b":1\r\n"
            with patch.object(data.subprocess, "run", return_value=sql) as database, \
                    patch.object(data.socket, "create_connection", side_effect=[OSError("Redis unavailable"), connection]):
                with self.assertRaises(OSError):
                    data.cleanup_manifest(path)
                expected_key = "v2:products:" + hashlib.sha256(b"test-dsn").hexdigest() + ":9:1"
                self.assertEqual(json.loads(path.read_text())["cache_keys"], [expected_key])
                data.cleanup_manifest(path)
                self.assertEqual(database.call_count, 1)
                redis.sendall.assert_called_once_with(f"*2\r\n$3\r\nDEL\r\n${len(expected_key)}\r\n{expected_key}\r\n".encode())
            self.assertTrue(json.loads(path.read_text())["cleaned"])

    def test_refused_sql_does_not_authorize_cache_deletion(self):
        with tempfile.TemporaryDirectory() as directory, patch.dict(os.environ, DATABASE_URL="test-dsn"):
            path = Path(directory) / "fixture.json"
            path.write_text(json.dumps({"cleaned": False}))
            refused = SimpleNamespace(returncode=3, stdout="CACHE_PRODUCT=9:1\n", stderr="foreign references")
            with patch.object(data.subprocess, "run", return_value=refused), \
                    patch.object(data.socket, "create_connection") as redis:
                with self.assertRaisesRegex(RuntimeError, "owned-data cleanup refused"):
                    data.cleanup_manifest(path)
                redis.assert_not_called()
            self.assertNotIn("cache_keys", json.loads(path.read_text()))
