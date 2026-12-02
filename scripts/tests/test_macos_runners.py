"""macOS jobs run on macos-latest (or the explicit Intel label).

Jobs pinned to macos-15 waited 15 minutes for a runner and were cancelled
repeatedly on 2026-12-01/02 (Native menu, draft DMG release), while
macos-latest jobs started at once.
"""
import pathlib
import re
import unittest

WORKFLOWS = pathlib.Path(__file__).resolve().parents[2] / '.github/workflows'
ALLOWED = {'macos-latest', 'macos-26-intel'}


class MacOSRunnerTests(unittest.TestCase):
    def test_macos_jobs_use_available_runner_labels(self):
        for path in sorted(WORKFLOWS.glob('*.yml')):
            for label in re.findall(r"runs-on:.*?\b(macos-[0-9a-z.-]+)", path.read_text()):
                with self.subTest(workflow=path.name, label=label):
                    self.assertIn(label, ALLOWED)


if __name__ == '__main__':
    unittest.main()
