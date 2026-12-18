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
            minimum_system="10.14.0",
        )
        item = ET.fromstring(xml).find("channel/item")
        self.assertEqual(item.find(SPARKLE + "version").text, "2026.12.18.2")
        self.assertEqual(item.find(SPARKLE + "shortVersionString").text, "2026.12.18.2")
        self.assertEqual(item.find(SPARKLE + "minimumSystemVersion").text, "10.14.0")
        self.assertEqual(item.find(SPARKLE + "releaseNotesLink").text, "https://github.com/o/r/releases/tag/v2026.12.18.2")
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
                                   pub_date="d", notes_url="https://x/<n>", minimum_system="10.14.0")
        ET.fromstring(xml)  # well-formed


if __name__ == "__main__":
    unittest.main()
