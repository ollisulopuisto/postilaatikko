import pathlib
import re
import shutil
import subprocess
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
from check_macos_arch import binary_problems, go_build_info  # noqa: E402


class CheckMacOSArchTests(unittest.TestCase):
    def test_accepts_the_right_processor_with_native_code(self):
        self.assertEqual(binary_problems('helper', 'arm64\n', 'build\tCGO_ENABLED=1\n', 'arm64'), [])
        self.assertEqual(binary_problems('helper', 'x86_64\n', 'build\tCGO_ENABLED=1\n', 'amd64'), [])

    def test_refuses_the_build_machines_own_processor(self):
        self.assertEqual(len(binary_problems('helper', 'x86_64\n', 'build\tCGO_ENABLED=1\n', 'arm64')), 1)

    def test_refuses_a_program_without_native_code(self):
        self.assertEqual(len(binary_problems('helper', 'arm64\n', 'build\tCGO_ENABLED=0\n', 'arm64')), 1)

    def test_accepts_the_launcher_which_is_not_a_go_program(self):
        self.assertEqual(binary_problems('postilaatikko-helper', 'arm64\n', '', 'arm64'), [])
        self.assertEqual(len(binary_problems('postilaatikko-helper', 'x86_64\n', '', 'arm64')), 1)

    def test_refuses_an_app_that_is_not_a_go_program(self):
        self.assertEqual(len(binary_problems('postilaatikko', 'arm64\n', '', 'arm64')), 1)

    @unittest.skipUnless(sys.platform == 'darwin' and shutil.which('go'), 'needs a Mac')
    def test_reads_a_program_that_go_did_not_build(self):
        self.assertEqual(go_build_info('/bin/ls'), '')
        self.assertIn('CGO_ENABLED=', go_build_info(shutil.which('go')))

    def test_makefile_builds_the_launcher_for_the_apps_processor(self):
        for goarch, arch in (('arm64', 'arm64'), ('amd64', 'x86_64')):
            command = subprocess.run(['make', '-n', 'helper-launcher', f'GOARCH={goarch}'], cwd=ROOT,
                                     check=True, capture_output=True, text=True).stdout
            self.assertIn(f' -arch {arch} ', command)
            self.assertIn('Contents/MacOS/postilaatikko-helper"', command)

    def test_release_and_manual_builds_check_the_app_before_signing(self):
        for name in ('release-macos.yml', 'build-macos.yml'):
            with self.subTest(workflow=name):
                text = (ROOT / '.github/workflows' / name).read_text()
                self.assertIn('check_macos_arch.py build/bin/postilaatikko.app "$GOARCH"', text)
                self.assertLess(text.index('check_macos_arch.py'), text.index('scripts/sign_macos_app.sh'))

    def test_release_uses_the_machines_that_can_be_had(self):
        text = (ROOT / '.github/workflows/release-macos.yml').read_text()
        self.assertEqual(re.findall(r'runner: (\S+)', text), ['macos-26-intel', 'macos-26-intel'])


if __name__ == '__main__':
    unittest.main()
