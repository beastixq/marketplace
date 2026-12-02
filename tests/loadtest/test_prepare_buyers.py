import unittest
from unittest.mock import call, patch

from prepare_buyers import prepare_buyer, verify_buyer_login


class PrepareBuyersTests(unittest.TestCase):
    @patch("prepare_buyers.post")
    def test_registers_logs_in_and_creates_complete_v2_address(self, post):
        post.side_effect = [{"id": 10}, {"access_token": "token"}, {"id": 20}]

        prepare_buyer("http://localhost", 1, "test-password")

        self.assertEqual(post.call_args_list, [
            call("http://localhost", "/api/v2/users", {
                "email": "p1@lab4.test", "password": "test-password",
                "full_name": "p1 p1", "role": "buyer",
            }, expected_status=201),
            call("http://localhost", "/api/v2/tokens", {
                "email": "p1@lab4.test", "password": "test-password",
            }, 201),
            call("http://localhost", "/api/v2/users/me/addresses", {
                "city": "c1", "street": "s1", "house": "1",
                "zip_code": "123456", "is_default": True,
            }, expected_status=201, token="token"),
        ])

    @patch("prepare_buyers.post", return_value={"access_token": "token"})
    def test_verifies_login_using_v2_token_contract(self, post):
        verify_buyer_login("http://localhost", "test-password")

        post.assert_called_once_with("http://localhost", "/api/v2/tokens", {
            "email": "p1@lab4.test", "password": "test-password",
        }, 201)
