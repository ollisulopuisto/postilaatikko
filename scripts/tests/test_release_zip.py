import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]


@unittest.skipUnless(shutil.which('zip') and shutil.which('unzip'), 'needs zip and unzip')
class ReleaseZipTests(unittest.TestCase):
    def test_links_inside_the_app_stay_links(self):
        """A copy in place of a link breaks the signature of Sparkle, and so the app's."""
        workflow = (ROOT / '.github/workflows/release-macos.yml').read_text()
        command = re.search(r'^ *(zip .*"\$ZIP_NAME" "\$APP_BUNDLE")$', workflow, re.M).group(1)
        with tempfile.TemporaryDirectory() as name:
            folder = pathlib.Path(name)
            framework = folder / 'Test.app/Contents/Frameworks/Test.framework'
            (framework / 'Versions/B').mkdir(parents=True)
            (framework / 'Versions/B/Test').write_text('program')
            (framework / 'Test').symlink_to('Versions/B/Test')
            subprocess.run(['bash', '-c', command], cwd=folder, check=True, capture_output=True,
                           env={**os.environ, 'ZIP_NAME': 'test.zip', 'APP_BUNDLE': 'Test.app'})
            subprocess.run(['unzip', '-q', 'test.zip', '-d', 'out'], cwd=folder, check=True)
            link = folder / 'out' / framework.relative_to(folder) / 'Test'
            self.assertTrue(link.is_symlink())
            self.assertEqual(link.read_text(), 'program')


if __name__ == '__main__':
    unittest.main()
