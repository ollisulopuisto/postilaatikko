import pathlib
import re
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
from check_macos_arch import binary_problems  # noqa: E402


class CheckMacOSArchTests(unittest.TestCase):
    def test_accepts_the_right_processor_with_native_code(self):
        self.assertEqual(binary_problems('helper', 'arm64\n', 'build\tCGO_ENABLED=1\n', 'arm64'), [])
        self.assertEqual(binary_problems('helper', 'x86_64\n', 'build\tCGO_ENABLED=1\n', 'amd64'), [])

    def test_refuses_the_build_machines_own_processor(self):
        self.assertEqual(len(binary_problems('helper', 'x86_64\n', 'build\tCGO_ENABLED=1\n', 'arm64')), 1)

    def test_refuses_a_program_without_native_code(self):
        self.assertEqual(len(binary_problems('helper', 'arm64\n', 'build\tCGO_ENABLED=0\n', 'arm64')), 1)

    def test_makefile_builds_the_mac_helper_with_native_code(self):
        makefile = (ROOT / 'Makefile').read_text()
        line = re.search(r'^\t(.*)go build .*Contents/MacOS/postilaatikko-helper', makefile, re.M)
        self.assertIn('CGO_ENABLED=1', line.group(1))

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
