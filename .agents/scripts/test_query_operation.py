#!/usr/bin/env python3
"""Unit tests for query_operation.py URL validation and redirect handling."""

import unittest
import urllib.request

import query_operation


class TestValidateOperationUrl(unittest.TestCase):
    def test_valid_urls(self):
        valid = [
            "https://googleapis.com/v1/operations/123",
            "https://compute.googleapis.com/compute/v1/projects/p/global/operations/op-1",
            "https://us-central1-aiplatform.googleapis.com/v1/projects/p/locations/us-central1/operations/op_2.0",
        ]
        for url in valid:
            with self.subTest(url=url):
                self.assertEqual(query_operation.validate_operation_url(url), url)

    def test_rejects_lookalike_and_invalid_urls(self):
        invalid = [
            "https://evilgoogleapis.com/v1/operations/1",
            "https://x-googleapis.com/v1/operations/1",
            "https://googleapis.com.evil.com/v1/operations/1",
            "https://.googleapis.com/v1/operations/1",
            "https://a..googleapis.com/v1/operations/1",
            "http://compute.googleapis.com/v1/operations/1",
            "https://user@compute.googleapis.com/v1/operations/1",
            "https://compute.googleapis.com:8443/v1/operations/1",
            "https://compute.googleapis.com/v1/operations/1?foo=bar",
            "https://compute.googleapis.com/v1/operations/1#frag",
            "https://compute.googleapis.com/v1/../secret",
            "https://compute.googleapis.com/",
        ]
        for url in invalid:
            with self.subTest(url=url):
                with self.assertRaises(ValueError):
                    query_operation.validate_operation_url(url)

    def test_redirect_handler_blocks_cross_domain_redirect(self):
        handler = query_operation._GoogleapisOnlyRedirectHandler()
        orig_req = urllib.request.Request(
            "https://compute.googleapis.com/v1/operations/1",
            headers={"Authorization": "Bearer secret"},
        )
        for bad_target in [
            "https://evil.example/steal",
            "https://evilgoogleapis.com/v1/operations/1",
            "http://compute.googleapis.com/v1/operations/1",
        ]:
            with self.subTest(bad_target=bad_target):
                with self.assertRaises(ValueError):
                    handler.redirect_request(orig_req, None, 302, "Found", {}, bad_target)

    def test_redirect_handler_allows_googleapis_redirect(self):
        handler = query_operation._GoogleapisOnlyRedirectHandler()
        orig_req = urllib.request.Request(
            "https://compute.googleapis.com/v1/operations/1",
            headers={"Authorization": "Bearer secret"},
        )
        redirected = handler.redirect_request(
            orig_req,
            None,
            302,
            "Found",
            {},
            "https://compute.googleapis.com/v1/operations/2",
        )
        self.assertEqual(
            redirected.full_url,
            "https://compute.googleapis.com/v1/operations/2",
        )


if __name__ == "__main__":
    unittest.main()
