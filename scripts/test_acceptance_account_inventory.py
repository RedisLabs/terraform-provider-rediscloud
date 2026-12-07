import contextlib
import http.client
import io
import unittest
from unittest.mock import patch

import acceptance_account_inventory as inventory


def empty_account():
    return {path: {key: []} for _, path, key in inventory.COLLECTIONS}


def run_report(responses):
    requests = []

    def get(path):
        requests.append(path)
        body = responses[path]
        if isinstance(body, Exception):
            raise body
        return body

    output = io.StringIO()
    with contextlib.redirect_stdout(output):
        complete = inventory.report_inventory(get)
    return complete, output.getvalue(), requests


class InventoryTest(unittest.TestCase):
    def test_empty_account(self):
        responses = empty_account()
        responses["/acl/redisRules"]["redisRules"] = [
            {"name": name, "isDefault": True}
            for name in ["Full-Access", "Read-Write", "Read-Only"]
        ]
        complete, output, paths = run_report(responses)
        self.assertTrue(complete)
        self.assertCountEqual(paths, empty_account())
        self.assertIn("No resources are visible", output)

    def test_inventory_keeps_ids_and_paginates_both_subscription_types(self):
        responses = empty_account() | {
            "/subscriptions": {"subscriptions": [{"id": 17}]},
            "/fixed/subscriptions": {"subscriptions": [{"id": 28}]},
            "/acl/roles": {"roles": [{"id": 6, "name": "hidden-role-name"}]},
            "/acl/redisRules": {
                "redisRules": [
                    {"id": 18, "isDefault": True},
                    {"id": 42, "isDefault": False},
                ]
            },
            "/memory-stores": {
                "data": [{"storeId": "store-3", "llm": "hidden-model-details"}]
            },
        }
        for path, sub_id in [("/subscriptions", 17), ("/fixed/subscriptions", 28)]:
            for offset, ids in [(0, [101, 102]), (2, [103])]:
                databases = {
                    "subscriptionId": sub_id,
                    "databases": [
                        {"databaseId": value, "password": "hidden-password"}
                        for value in ids
                    ],
                }
                parent = [databases] if path == "/subscriptions" else databases
                responses[f"{path}/{sub_id}/databases?limit=2&offset={offset}"] = {
                    "subscription": parent
                }
        with patch.object(inventory, "PAGE_SIZE", 2):
            complete, output, paths = run_report(responses)
        self.assertTrue(complete)
        self.assertCountEqual(paths, responses)
        self.assertIn(
            "Database in Pro / Active-Active subscription 17 IDs: 101, 102, 103", output
        )
        self.assertIn(
            "Database in Essentials subscription 28 IDs: 101, 102, 103", output
        )
        self.assertIn("ACL role IDs: 6", output)
        self.assertIn("Custom ACL rule IDs: 42", output)
        self.assertIn("Agent Memory store IDs: store-3", output)
        self.assertNotIn("hidden-", output)

    def test_partial_inventory_and_invalid_ids_do_not_leak_api_values(self):
        responses = empty_account() | {
            "/fixed/subscriptions": {"message": "hidden-error-body"},
            "/acl/roles": {"roles": [{"id": 41}, {"id": "hidden-invalid-id"}]},
            "/acl/users": inventory.InventoryError("HTTP 403"),
            "/memory-stores": {"data": [{"storeId": "hidden-id\n## injected"}]},
        }
        complete, output, paths = run_report(responses)
        self.assertFalse(complete)
        self.assertCountEqual(paths, responses)
        self.assertIn("Essentials subscription inventory incomplete", output)
        self.assertIn("ACL role IDs: 41", output)
        self.assertIn("HTTP 403", output)
        self.assertIn("Resources are visible", output)
        self.assertNotIn("hidden-", output)
        self.assertNotIn("injected", output)

    def test_incomplete_inventory_with_no_known_resources_is_unknown(self):
        responses = empty_account() | {
            "/subscriptions": inventory.InventoryError("HTTP 503")
        }
        complete, output, _ = run_report(responses)
        self.assertFalse(complete)
        self.assertIn("Remaining resources unknown", output)

    def test_repeated_page_reports_known_ids_and_ends(self):
        responses = empty_account()
        responses["/subscriptions"] = {"subscriptions": [{"id": 17}]}
        parent = {"subscriptionId": 17, "databases": [{"databaseId": 10}]}
        for offset in [0, 1]:
            responses[f"/subscriptions/17/databases?limit=1&offset={offset}"] = {
                "subscription": [parent]
            }
        with patch.object(inventory, "PAGE_SIZE", 1):
            complete, output, _ = run_report(responses)
        self.assertFalse(complete)
        self.assertIn("duplicate database ID", output)
        self.assertIn("subscription 17 IDs: 10", output)

    def test_https_request_and_redirect_failure(self):
        class Socket:
            def __init__(self):
                self.request = b""

            def sendall(self, data):
                self.request += data

            def makefile(self, mode):
                return io.BytesIO(
                    b"HTTP/1.1 302 Found\r\nLocation: https://hidden.example/\r\n"
                    b"Content-Length: 12\r\n\r\nhidden-error"
                )

            def close(self):
                pass

        sock = Socket()
        env = {
            "REDISCLOUD_URL": "https://cloud.invalid/v1/",
            "REDISCLOUD_ACCESS_KEY": "demo-key",
            "REDISCLOUD_SECRET_KEY": "demo-secret",
        }
        with patch.object(
            http.client.HTTPSConnection,
            "connect",
            lambda conn: setattr(conn, "sock", sock),
        ):
            with self.assertRaisesRegex(inventory.InventoryError, "^HTTP 302$"):
                inventory.api_reader(env)("/subscriptions")
        self.assertIn(b"GET /v1/subscriptions HTTP/1.1\r\n", sock.request)
        self.assertIn(b"Host: cloud.invalid\r\n", sock.request)
        self.assertIn(b"X-Api-Secret-Key: demo-secret\r\n", sock.request)
        self.assertIn(b"X-Api-Key: demo-key\r\n", sock.request)
        self.assertEqual(sock.request.count(b"GET "), 1)

    def test_private_input_errors_are_sanitized(self):
        output = io.StringIO()
        env = {
            "REDISCLOUD_URL": "https://[hidden",
            "REDISCLOUD_ACCESS_KEY": "hidden",
            "REDISCLOUD_SECRET_KEY": "hidden",
        }
        with (
            patch.dict("os.environ", env, clear=True),
            contextlib.redirect_stdout(output),
        ):
            self.assertEqual(inventory.main(), 1)
        self.assertIn("Inventory unavailable", output.getvalue())
        self.assertNotIn("hidden", output.getvalue())


if __name__ == "__main__":
    unittest.main()
