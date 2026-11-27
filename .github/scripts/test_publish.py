"""Exercise release interruption/retry safety offline, without a GitHub mutation."""
import copy
import json
import subprocess
import tempfile
import unittest
from hashlib import sha256
from pathlib import Path
from unittest.mock import patch

import publish_release as publisher


class FakeGitHub:
    def __init__(self, release=None):
        self.state = copy.deepcopy(release)
        self.calls = []
        self.fail_upload = False
        self.fail_publish = False
        self.noop_publish = False
        self.noop_upload = False
        self.downloads = {}

    def release(self, tag):
        self.calls.append(("read", tag))
        return copy.deepcopy(self.state)

    def create_draft(self, tag):
        self.calls.append(("create", tag))
        self.state = {"id": 1, "tag_name": tag, "draft": True, "assets": [], "html_url": "https://github.com/test/test/releases/tag/" + tag}

    def upload(self, tag, paths):
        self.calls.append(("upload", [p.name for p in paths]))
        if self.noop_upload:
            return
        for path in paths:
            raw = path.read_bytes()
            self.state["assets"].append({"id": len(self.state["assets"]) + 1, "name": path.name, "state": "uploaded", "size": len(raw), "digest": "sha256:" + sha256(raw).hexdigest()})
            if self.fail_upload:
                raise RuntimeError("synthetic interrupted partial upload")

    def publish(self, tag):
        self.calls.append(("publish", tag))
        if self.fail_publish:
            raise RuntimeError("synthetic publish failure")
        if not self.noop_publish:
            self.state["draft"] = False

    def download(self, asset):
        self.calls.append(("download", asset["name"]))
        return self.downloads[asset["name"]]


class PublishTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.paths = {}
        self.tag = "v0.1.0"
        for name in ["test.zip", "test.omc.json", "checksums.txt"]:
            path = Path(self.temp.name) / name
            path.write_bytes(("public release bytes: " + name).encode())
            self.paths[name] = path

    def existing(self, count=0, draft=True):
        client = FakeGitHub()
        client.create_draft(self.tag)
        client.upload(self.tag, list(self.paths.values())[:count])
        client.state["draft"] = draft
        client.calls.clear()
        return client

    def test_new_release_is_explicit_draft_then_verified_publication(self):
        client = FakeGitHub()
        result = publisher.publish(client, self.tag, self.paths)
        self.assertFalse(result["draft"])
        self.assertEqual([op for op, _ in client.calls], ["read", "create", "read", "upload", "read", "publish", "read"])

    def test_partial_draft_uploads_only_missing_and_publishes(self):
        client = self.existing(count=1)
        self.assertFalse(publisher.publish(client, self.tag, self.paths)["draft"])
        uploaded = next(value for op, value in client.calls if op == "upload")
        self.assertEqual(set(uploaded), set(self.paths) - {"test.zip"})

    def test_published_complete_identical_rerun_has_no_mutations(self):
        client = self.existing(count=3, draft=False)
        self.assertFalse(publisher.publish(client, self.tag, self.paths)["draft"])
        self.assertEqual([op for op, _ in client.calls], ["read"])

    def test_conflicting_same_name_refuses_draft_or_published_overwrite(self):
        for draft in [True, False]:
            with self.subTest(draft=draft):
                client = self.existing(count=3, draft=draft)
                client.state["assets"][0]["digest"] = "sha256:" + "0" * 64
                with self.assertRaisesRegex(ValueError, "immutable remote asset bytes conflict"):
                    publisher.publish(client, self.tag, self.paths)

    def test_lookup_failure_is_not_mistaken_for_missing_release(self):
        gh = publisher.GitHub("test/test")
        with patch.object(publisher.subprocess, "run", return_value=subprocess.CompletedProcess([], 1, "", "gh: failure (HTTP 403)")):
            with self.assertRaisesRegex(RuntimeError, "refusing to infer absence"):
                gh.release(self.tag)


if __name__ == "__main__":
    unittest.main()
