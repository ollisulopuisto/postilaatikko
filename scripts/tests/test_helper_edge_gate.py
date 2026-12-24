import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))

import helper_edge_gate as gate  # noqa: E402

ACTIONS = {'id': 15368, 'slug': 'github-actions'}


def lint(conclusion='success', app=ACTIONS, name='Lint', status='completed'):
    return {'name': name, 'status': status, 'conclusion': conclusion, 'app': app}


class TestsPassed(unittest.TestCase):
    def test_only_a_finished_green_gate_counts(self):
        self.assertTrue(gate.tests_passed([lint()]))
        for conclusion in ('failure', 'cancelled', 'skipped', 'neutral', 'timed_out', None):
            self.assertFalse(gate.tests_passed([lint(conclusion)]), conclusion)
        self.assertFalse(gate.tests_passed([lint(status='in_progress')]))

    def test_no_answer_is_not_a_pass(self):
        self.assertFalse(gate.tests_passed([]))
        self.assertFalse(gate.tests_passed([lint(name='Type check')]))

    def test_another_app_cannot_report_the_gate(self):
        self.assertFalse(gate.tests_passed([lint(app={'id': 1, 'slug': 'someone'})]))

    def test_one_red_gate_beside_a_green_one_is_not_a_pass(self):
        self.assertFalse(gate.tests_passed([lint(), lint('failure')]))


class HelperChanged(unittest.TestCase):
    def test_what_goes_into_the_helper(self):
        for path in ('internal/imap/client.go', 'go.mod', 'go.sum', 'VERSION',
                     'internal/database/schema.sql', '.github/workflows/helper-edge.yml', 'something-new'):
            self.assertTrue(gate.helper_changed([path]), path)

    def test_what_does_not(self):
        self.assertFalse(gate.helper_changed(['CHANGELOG.md', 'docs/API.md', 'frontend/src/App.svelte']))
        self.assertFalse(gate.helper_changed([]))


class Decide(unittest.TestCase):
    head = subprocess.run(['git', 'rev-parse', 'HEAD'], cwd=ROOT, check=True, capture_output=True, text=True).stdout.strip()

    def test_red_tests_stop_even_a_run_started_by_hand(self):
        self.assertFalse(gate.decide([lint('failure')], self.head, '', force=True)[0])

    def test_the_published_commit_is_not_published_again(self):
        self.assertFalse(gate.decide([lint()], self.head, self.head)[0])
        self.assertTrue(gate.decide([lint()], self.head, self.head, force=True)[0])

    def test_an_unknown_published_commit_does_not_hold_back_a_tested_one(self):
        self.assertTrue(gate.decide([lint()], self.head, '')[0])
        self.assertTrue(gate.decide([lint()], self.head, '0' * 40)[0])


class Workflow(unittest.TestCase):
    text = (ROOT / '.github/workflows/helper-edge.yml').read_text()

    def test_runs_after_ci_and_never_straight_from_a_push(self):
        triggers = self.text.split('\non:\n', 1)[1].split('\npermissions:', 1)[0]
        self.assertIn('workflow_run:', triggers)
        self.assertNotRegex(triggers, r'(?m)^  push:')

    def test_the_gate_runs_before_anything_is_built_or_published(self):
        gate_at = self.text.index('scripts/helper_edge_gate.py')
        for later in ('go build', 'attest-build-provenance', 'gh release delete'):
            self.assertLess(gate_at, self.text.index(later), later)

    def test_no_other_run_can_interrupt_publishing(self):
        # Publishing deletes the release and creates it again. A run that will
        # publish nothing must not even wait in line: it would replace one that
        # will. So the line belongs to the job, behind its condition.
        head, jobs = self.text.split('\njobs:\n', 1)
        self.assertNotIn('concurrency:', head)
        self.assertIn('    concurrency:\n      group: helper-edge\n      cancel-in-progress: false\n', jobs)

    def test_a_run_started_by_hand_publishes_only_main(self):
        self.assertIn("(github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main')", self.text)

    def test_the_version_file_cannot_set_the_workflows_environment(self):
        self.assertNotIn('GITHUB_ENV', self.text)
        script = re.search(r'(?s)( +version\(\) \{.*?\n +\}\n)', self.text).group(1)
        for content, ok in (('2026.12.24.1', True), ('2026.12.24.1\nPATH=/tmp', False), ('$(id)', False), ('', False)):
            with self.subTest(content=content), tempfile.TemporaryDirectory() as directory:
                (pathlib.Path(directory) / 'VERSION').write_text(content + '\n')
                run = subprocess.run(['bash', '-c', 'set -euo pipefail\n' + script + 'V="$(version)"\necho "$V"'], cwd=directory,
                                     env={'PATH': '/usr/bin:/bin', 'GITHUB_RUN_NUMBER': '7'}, capture_output=True, text=True, check=False)
                self.assertEqual(run.returncode == 0, ok, run.stderr)
                if ok:
                    self.assertEqual(run.stdout, 'v2026.12.24.1.7\n')

    def test_builds_the_tested_commit(self):
        self.assertIn('ref: ${{ env.TESTED_SHA }}', self.text)
        self.assertNotIn('--target "$GITHUB_SHA"', self.text)

    def test_every_step_after_the_gate_obeys_it(self):
        after = self.text.split('scripts/helper_edge_gate.py', 1)[1]
        steps = re.findall(r'(?m)^      - (?:name|uses): .*(?:\n(?!      - ).*)*', after)
        self.assertGreaterEqual(len(steps), 5)
        for step in steps:
            self.assertIn("if: steps.gate.outputs.publish == 'true'", step)


if __name__ == '__main__':
    unittest.main()
