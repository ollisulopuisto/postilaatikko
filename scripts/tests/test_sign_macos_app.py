import pathlib
import plistlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]


@unittest.skipUnless(sys.platform == 'darwin', 'needs codesign')
class SignMacOSAppTests(unittest.TestCase):
    def test_the_helper_keeps_its_own_identity(self):
        """launchd ties a login item to the identity of the program it starts."""
        with tempfile.TemporaryDirectory() as folder:
            app = pathlib.Path(folder) / 'Test.app'
            programs = app / 'Contents/MacOS'
            programs.mkdir(parents=True)
            (app / 'Contents/Info.plist').write_bytes(plistlib.dumps(
                {'CFBundleExecutable': 'postilaatikko', 'CFBundleIdentifier': 'test.example.app', 'CFBundlePackageType': 'APPL'}))
            for name in ('postilaatikko', 'postilaatikko-helper'):
                subprocess.run(['cc', '-x', 'c', '-o', str(programs / name), '-'], check=True, text=True,
                               input='int main(void) { return 0; }\n')
            subprocess.run([str(ROOT / 'scripts/sign_macos_app.sh'), str(app), '-',
                            str(ROOT / 'build/darwin/entitlements.plist')], check=True, capture_output=True)
            for name, identity in (('postilaatikko', 'test.example.app'), ('postilaatikko-helper', 'postilaatikko-helper')):
                shown = subprocess.run(['codesign', '-dv', str(programs / name)], check=True, capture_output=True,
                                       text=True).stderr
                self.assertIn(f'Identifier={identity}\n', shown)
                self.assertIn('runtime', shown)


if __name__ == '__main__':
    unittest.main()
