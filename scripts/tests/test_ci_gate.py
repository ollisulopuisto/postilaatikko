"""Exercise the actual inline aggregate gate with Actions' Bash options."""
import os
import pathlib
import subprocess
import textwrap
import unittest

WORKFLOW = pathlib.Path(__file__).resolve().parents[2] / '.github/workflows/ci.yml'


class GateTests(unittest.TestCase):
    def test_required_status_names_stay_compatible(self):
        workflow = WORKFLOW.read_text()
        for name in ['Version consistency', 'Lint', 'Type check', 'Test']:
            with self.subTest(name=name):
                self.assertIn(f'    name: {name}\n', workflow)
        self.assertIn('    if: always()\n', workflow)
        self.assertNotIn('    paths:', workflow)
        self.assertNotIn('    paths-ignore:', workflow)

    def test_actual_gate_fails_closed(self):
        # The gate is the final run block; execute that shell, not a Python
        # reimplementation, to catch set -e and skipped-job edge cases.
        shell = textwrap.dedent(WORKFLOW.read_text().rsplit('        run: |\n', 1)[1])
        cases = [
            ('success', 'false', 'skipped', 'false', 'skipped', True),
            ('success', 'true', 'success', 'false', 'skipped', True),
            ('success', 'false', 'skipped', 'true', 'success', True),
            ('success', 'true', 'success', 'true', 'success', True),
            ('success', 'true', 'failure', 'true', 'success', False),
            ('success', 'true', 'success', 'true', 'failure', False),
            ('success', 'true', 'skipped', 'false', 'skipped', False),
            ('success', 'false', 'skipped', 'true', 'cancelled', False),
            ('failure', '', 'skipped', '', 'skipped', False),
            ('cancelled', 'false', 'skipped', 'false', 'skipped', False),
            ('success', '', 'skipped', '', 'skipped', False),
        ]
        keys = ['VERSION_RESULT', 'FRONTEND_REQUIRED', 'FRONTEND_RESULT',
                'BACKEND_REQUIRED', 'BACKEND_RESULT']
        # A failed native bridge compile cannot hide behind a passing Linux job.
        cases.append(('success', 'true', 'success', 'true', 'success', False))
        for *values, expected in cases:
            with self.subTest(values=values):
                result = subprocess.run(
                    ['bash', '--noprofile', '--norc', '-e', '-o', 'pipefail', '-c', shell],
                    env={**os.environ, **dict(zip(keys, values)), 'NATIVE_MENU_RESULT': 'failure' if tuple(values) == ('success', 'true', 'success', 'true', 'success') and not expected else ('success' if values[3] == 'true' else 'skipped'),
                         'NATIVE_MENU_REQUIRED': values[3] if values[3] in ('true', 'false') else 'false',
                         'BROWSER_RESULT': values[2], 'GOLINT_RESULT': values[4], 'LINUX_HELPER_RESULT': 'success' if values[3] == 'true' else 'skipped'}, capture_output=True,
                )
                self.assertEqual(result.returncode == 0, expected, result.stderr)
        # The real-systemd Linux helper job is required whenever backend checks are.
        for linux_result, expected in [('failure', False), ('skipped', False), ('cancelled', False), ('success', True)]:
            with self.subTest(linux_helper=linux_result):
                env = {**os.environ, **dict(zip(keys, ['success', 'false', 'skipped', 'true', 'success'])),
                       'NATIVE_MENU_REQUIRED': 'true', 'BROWSER_RESULT': 'skipped', 'GOLINT_RESULT': 'success',
                       'NATIVE_MENU_RESULT': 'success', 'LINUX_HELPER_RESULT': linux_result}
                result = subprocess.run(['bash', '--noprofile', '--norc', '-e', '-o', 'pipefail', '-c', shell], env=env, capture_output=True)
                self.assertEqual(result.returncode == 0, expected, result.stderr)


    def test_gate_native_menu_and_browser_shards(self):
        shell = textwrap.dedent(WORKFLOW.read_text().rsplit('        run: |\n', 1)[1])
        base = {'VERSION_RESULT': 'success', 'FRONTEND_REQUIRED': 'true', 'FRONTEND_RESULT': 'success',
                'BACKEND_REQUIRED': 'true', 'BACKEND_RESULT': 'success', 'LINUX_HELPER_RESULT': 'success', 'GOLINT_RESULT': 'success'}
        cases = [
            # Native menu not needed for this change: skipped is fine.
            ({'NATIVE_MENU_REQUIRED': 'false', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'success'}, True),
            # Needed but skipped or cancelled: fail closed.
            ({'NATIVE_MENU_REQUIRED': 'true', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'success'}, False),
            ({'NATIVE_MENU_REQUIRED': 'true', 'NATIVE_MENU_RESULT': 'cancelled', 'BROWSER_RESULT': 'success'}, False),
            ({'NATIVE_MENU_REQUIRED': '', 'NATIVE_MENU_RESULT': 'success', 'BROWSER_RESULT': 'success'}, False),
            # Browser shards are required with the frontend.
            ({'NATIVE_MENU_REQUIRED': 'false', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'failure'}, False),
            ({'NATIVE_MENU_REQUIRED': 'false', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'skipped'}, False),
            # The Go linter runs as its own job and is required with the backend.
            ({'NATIVE_MENU_REQUIRED': 'false', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'success', 'GOLINT_RESULT': 'failure'}, False),
            ({'NATIVE_MENU_REQUIRED': 'false', 'NATIVE_MENU_RESULT': 'skipped', 'BROWSER_RESULT': 'success', 'GOLINT_RESULT': 'skipped'}, False),
        ]
        for extra, expected in cases:
            with self.subTest(**extra):
                result = subprocess.run(['bash', '--noprofile', '--norc', '-e', '-o', 'pipefail', '-c', shell],
                                        env={**os.environ, **base, **extra}, capture_output=True)
                self.assertEqual(result.returncode == 0, expected, result.stderr)

    def test_main_runs_full_ci_and_keeps_push_runs(self):
        text = WORKFLOW.read_text()
        self.assertRegex(text, r"on:\n  pull_request:\n  push:\n    branches: \[main\]")
        self.assertIn("cancel-in-progress: ${{ github.event_name != 'push' }}", text)
        self.assertIn('--test-shard=${{ matrix.shard }}/3', text)
        # Chromium is cached per Playwright version instead of downloaded per shard.
        self.assertIn('path: ~/.cache/ms-playwright', text)
        self.assertIn('key: playwright-chromium-${{ runner.os }}-1.65.1', text)
        build = (WORKFLOW.parent / 'build-macos.yml').read_text()
        self.assertIn('cancel-in-progress: false', build)

if __name__ == '__main__':
    unittest.main()
