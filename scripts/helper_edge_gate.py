#!/usr/bin/env python3
"""Decide whether a commit on main may be published as the edge helper.

Servers install that build by themselves within minutes, so a commit is
published only when CI's own gate is green for exactly that commit. A commit
that changes nothing the helper is built from is not published again. Without
a clear answer about the tests nothing is published; without a clear answer
about the changes the tested commit is.
"""
import argparse
import json
import os
import pathlib
import subprocess

from ci_scope import changed_paths

GATE = 'Lint'  # ci.yml's job that fails unless every selected check passed
GITHUB_ACTIONS_APP = 15368


def tests_passed(check_runs):
    """True only if CI's gate finished green, and nothing but green."""
    gate = [run for run in check_runs
            if run.get('name') == GATE and (run.get('app') or {}).get('id') == GITHUB_ACTIONS_APP]
    return bool(gate) and all(
        run.get('status') == 'completed' and run.get('conclusion') == 'success' for run in gate)


def helper_changed(paths):
    """Whether any path can change the helper; an unknown path can."""
    for path in paths:
        if path.startswith(('frontend/', 'docs/')):
            continue
        if '/' not in path and (path.endswith('.md') or path == 'LICENSE'):
            continue
        return True
    return False


def is_ancestor(older, newer):
    result = subprocess.run(['git', 'merge-base', '--is-ancestor', older, newer], check=False,
                            stderr=subprocess.DEVNULL)
    return result.returncode == 0


def decide(check_runs, sha, published, force=False):
    """Return (publish, reason)."""
    if not tests_passed(check_runs):
        return False, f'{GATE} is not green for {sha}'
    if force:
        return True, 'tests are green; started by hand'
    if not published:
        return True, 'tests are green; no published commit to compare with'
    if published == sha or is_ancestor(sha, published):
        return False, f'{published} is published already and is not older'
    if not is_ancestor(published, sha):
        return True, f'tests are green; {published} is not in this history'
    if not helper_changed(changed_paths(published)):
        return False, f'nothing the helper is built from changed since {published}'
    return True, f'tests are green; the helper changed since {published}'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check-runs', required=True, help='JSON file: the check-runs answer for the commit')
    parser.add_argument('--sha', required=True)
    parser.add_argument('--published', default='', help='commit of the current helper-edge release')
    parser.add_argument('--force', action='store_true', help='publish even if the helper did not change')
    args = parser.parse_args()
    answer = json.loads(pathlib.Path(args.check_runs).read_text())
    publish, reason = decide(answer['check_runs'], args.sha, args.published, args.force)
    print(('Publishing: ' if publish else 'Not publishing: ') + reason)
    destination = os.environ.get('GITHUB_OUTPUT')
    if destination:
        with pathlib.Path(destination).open('a') as stream:
            stream.write(f'publish={str(publish).lower()}\n')


if __name__ == '__main__':
    main()
