#!/usr/bin/env python3
"""Checks that an app bundle was built for the processor it is offered to.

The Apple silicon app is built on Intel machines. Go then leaves out native
macOS code without an error unless CGO_ENABLED=1, so that is checked too.
Usage: scripts/check_macos_arch.py APP arm64|amd64
"""
import pathlib
import subprocess
import sys

LIPO_NAMES = {'arm64': 'arm64', 'amd64': 'x86_64'}


def output(*command):
    return subprocess.run(command, check=True, capture_output=True, text=True).stdout


def go_build_info(program):
    """How Go built a program, or nothing when it is not a Go program."""
    return subprocess.run(['go', 'version', '-m', program], check=False, capture_output=True, text=True).stdout


def binary_problems(name, archs, build_info, goarch):
    """What is wrong with one program, given lipo's and go's answers."""
    problems = []
    if archs.split() != [LIPO_NAMES[goarch]]:
        problems.append(f'{name} is built for {archs.strip()}, not {LIPO_NAMES[goarch]}')
    # The bundled helper is a small C program that starts the app program.
    launcher = name.endswith('-helper') and not build_info
    if not launcher and 'CGO_ENABLED=1' not in build_info:
        problems.append(f'{name} is built without native macOS code (CGO_ENABLED=1)')
    return problems


def check(app, goarch):
    contents = pathlib.Path(app) / 'Contents'
    programs = sorted((contents / 'MacOS').iterdir())
    problems = [] if len(programs) == 2 else [f'expected the app and the helper, found {len(programs)} programs']
    for program in programs:
        problems += binary_problems(
            program.name, output('lipo', '-archs', str(program)), go_build_info(str(program)), goarch)
    sparkle = contents / 'Frameworks/Sparkle.framework/Versions/B/Sparkle'
    if sparkle.exists() and LIPO_NAMES[goarch] not in output('lipo', '-archs', str(sparkle)).split():
        problems.append(f'Sparkle does not run on {LIPO_NAMES[goarch]}')
    return problems


if __name__ == '__main__':
    found = check(sys.argv[1], sys.argv[2])
    if found:
        sys.exit('\n'.join(found))
    print(f'{sys.argv[1]}: every program is built for {sys.argv[2]}, with native macOS code')
