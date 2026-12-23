import os
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "release_latest.sh"
TAG = "v2026.12.23.4"
ASSETS = [
    f"Postilaatikko-{TAG}-darwin-arm64.dmg", f"Postilaatikko-{TAG}-darwin-amd64.dmg",
    "appcast-arm64.xml", "appcast-amd64.xml",
    "postilaatikko-helper-linux-amd64", "postilaatikko-helper-linux-arm64", "SHA256SUMS",
]
FAKE_GH = """#!/bin/bash
echo "$*" >> "$FAKE/calls"
case "$1 $2" in
  "release view") [ -f "$FAKE/assets" ] || exit 1; cat "$FAKE/assets" ;;
  "release create") touch "$FAKE/assets" ;;
  "api "*) [ -f "$FAKE/latest" ] || exit 1; cat "$FAKE/latest" ;;
esac
"""


class ReleaseLatestTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name)
        gh = self.dir / "gh"
        gh.write_text(FAKE_GH, encoding="utf-8")
        gh.chmod(0o755)
        (self.dir / "calls").touch()

    def run_script(self, command, assets=None, latest="v2026.12.23.3"):
        if assets is not None:
            (self.dir / "assets").write_text("\n".join(assets), encoding="utf-8")
        (self.dir / "latest").write_text(latest, encoding="utf-8")
        env = {**os.environ, "PATH": f"{self.dir}:{os.environ['PATH']}", "FAKE": str(self.dir),
               "GH_REPO": "o/r", "PROMOTE_ATTEMPTS": "2", "PROMOTE_DELAY": "0"}
        return subprocess.run(["bash", str(SCRIPT), command, TAG], env=env, capture_output=True, text=True, check=False)

    def calls(self, word):
        return [line for line in (self.dir / "calls").read_text(encoding="utf-8").splitlines() if word in line]

    def test_a_new_release_is_not_latest_yet(self):
        self.assertEqual(self.run_script("create").returncode, 0)
        self.assertEqual(len(self.calls("release create")), 1)
        self.assertIn("--latest=false", self.calls("release create")[0])

    def test_an_existing_release_is_left_alone(self):
        self.assertEqual(self.run_script("create", ASSETS).returncode, 0)
        self.assertEqual(self.calls("release create"), [])

    def test_a_complete_release_becomes_latest(self):
        self.assertEqual(self.run_script("promote", ASSETS).returncode, 0)
        self.assertEqual(self.calls("release edit"), [f"release edit {TAG} --latest"])

    def test_a_release_missing_any_file_does_not(self):
        for missing in ASSETS:
            with self.subTest(missing=missing):
                result = self.run_script("promote", [name for name in ASSETS if name != missing])
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(missing, result.stdout + result.stderr)
        self.assertEqual(self.calls("release edit"), [])

    def test_a_late_rerun_never_replaces_a_newer_release(self):
        self.assertEqual(self.run_script("promote", ASSETS, latest="v2026.12.23.10").returncode, 0)
        self.assertEqual(self.calls("release edit"), [])

    def test_the_mac_workflow_creates_first_and_promotes_last(self):
        text = (ROOT / ".github/workflows/release-macos.yml").read_text(encoding="utf-8")
        create, build, promote = (text.index(f"\n  {job}:\n") for job in ("create-release", "build-and-publish", "mark-latest"))
        self.assertTrue(create < build < promote)
        self.assertIn("needs: create-release", text[build:promote])
        self.assertIn("needs: build-and-publish", text[promote:])
        self.assertNotIn("gh release create", text)


if __name__ == "__main__":
    unittest.main()
