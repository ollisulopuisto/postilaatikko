import sys
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import make_appcast  # noqa: E402

SPARKLE = "{http://www.andymatuschak.org/xml-namespaces/sparkle}"


class MakeAppcastTest(unittest.TestCase):
    def test_one_item_for_the_published_release(self):
        xml = make_appcast.appcast(
            version="2026.12.18.2",
            url="https://github.com/o/r/releases/download/v2026.12.18.2/Postilaatikko-v2026.12.18.2-darwin-arm64.dmg",
            length=123456,
            signature="c2lnbmF0dXJl",
            pub_date="Fri, 18 Dec 2026 17:00:00 +0000",
            notes_url="https://github.com/o/r/releases/tag/v2026.12.18.2",
            notes_html="<ul><li>One & two</li></ul>",
            minimum_system="10.14.0",
        )
        item = ET.fromstring(xml).find("channel/item")
        self.assertEqual(item.find(SPARKLE + "version").text, "2026.12.18.2")
        self.assertEqual(item.find(SPARKLE + "shortVersionString").text, "2026.12.18.2")
        self.assertEqual(item.find(SPARKLE + "minimumSystemVersion").text, "10.14.0")
        # A link here makes the update window load the whole GitHub page.
        self.assertIsNone(item.find(SPARKLE + "releaseNotesLink"))
        self.assertEqual(item.find("description").text, "<ul><li>One & two</li></ul>")
        self.assertEqual(item.find(SPARKLE + "fullReleaseNotesLink").text, "https://github.com/o/r/releases/tag/v2026.12.18.2")
        enclosure = item.find("enclosure")
        self.assertTrue(enclosure.get("url").endswith("-darwin-arm64.dmg"))
        self.assertEqual(enclosure.get("length"), "123456")
        self.assertEqual(enclosure.get(SPARKLE + "edSignature"), "c2lnbmF0dXJl")

    def test_sign_update_output_is_parsed(self):
        out = 'sparkle:edSignature="abc+/=" length="42"\n'
        self.assertEqual(make_appcast.parse_sign_update(out), ("abc+/=", 42))

    def test_unexpected_sign_update_output_fails(self):
        with self.assertRaises(ValueError):
            make_appcast.parse_sign_update("error: no key")

    def test_values_are_escaped(self):
        xml = make_appcast.appcast(version="1", url="https://x/a?b=1&c=2", length=1, signature="s",
                                   pub_date="d", notes_url="https://x/<n>", notes_html="a ]]> b", minimum_system="10.14.0")
        self.assertEqual(ET.fromstring(xml).find("channel/item/description").text, "a ]]> b")

    CHANGELOG = """# CHANGELOG

## [Unreleased]

- Not out yet.

## Postilaatikko 2026.12.23.4

- Faster **archive** of `mail` & <tags>,
  on two lines.
- Second.

## Postilaatikko 2026.12.23.3

### List

- Older.

## Postilaatikko 2026.12.23.2

- Oldest.
"""

    def test_notes_come_from_the_changelog(self):
        html = make_appcast.release_notes(self.CHANGELOG, "2026.12.23.4")
        self.assertIn("<li>Faster <strong>archive</strong> of <code>mail</code> &amp; &lt;tags&gt;, on two lines.</li>", html)
        self.assertNotIn("Not out yet", html)
        self.assertIn("<h3>List</h3>", html)
        self.assertLess(html.index("Second."), html.index("Older."))

    def test_sparkle_can_hide_versions_already_installed(self):
        html = make_appcast.release_notes(self.CHANGELOG, "2026.12.23.4")
        self.assertIn('<h2 data-sparkle-version="2026.12.23.3">2026.12.23.3</h2>', html)
        self.assertIn(".sparkle-installed-version ~ *", html)

    def test_notes_start_at_the_released_version(self):
        html = make_appcast.release_notes(self.CHANGELOG, "2026.12.23.3")
        self.assertNotIn("Second.", html)
        self.assertIn("Oldest.", html)

    def test_a_version_without_notes_fails(self):
        with self.assertRaises(ValueError):
            make_appcast.release_notes(self.CHANGELOG, "2026.12.23.9")

    def test_the_repository_changelog_has_notes_for_this_version(self):
        root = Path(__file__).resolve().parents[2]
        version = (root / "VERSION").read_text(encoding="utf-8").strip()
        html = make_appcast.release_notes((root / "CHANGELOG.md").read_text(encoding="utf-8"), version)
        self.assertIn(f'data-sparkle-version="{version}"', html)
        self.assertIn("<li>", html)


if __name__ == "__main__":
    unittest.main()
