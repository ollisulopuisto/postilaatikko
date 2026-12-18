#!/usr/bin/env python3
"""Writes the Sparkle appcast for one architecture of a published release.

The release workflow signs each notarized DMG with Sparkle's sign_update
(EdDSA, key from the SPARKLE_ED_PRIVATE_KEY secret) and attaches
appcast-<arch>.xml to the release. The app reads it from
releases/latest/download/, so only published releases reach users.

Usage: make_appcast.py VERSION DMG_URL NOTES_URL MIN_SYSTEM < sign_update output
"""
import re
import sys
from email.utils import formatdate
from xml.sax.saxutils import escape, quoteattr

_SIGN_UPDATE = re.compile(r'sparkle:edSignature="([A-Za-z0-9+/=]+)"\s+length="(\d+)"')


def parse_sign_update(output: str) -> tuple[str, int]:
    """Returns (signature, length) from sign_update's output."""
    match = _SIGN_UPDATE.search(output)
    if not match:
        raise ValueError("sign_update gave no signature: " + output.strip()[:200])
    return match.group(1), int(match.group(2))


def appcast(*, version: str, url: str, length: int, signature: str, pub_date: str,
            notes_url: str, minimum_system: str) -> str:
    return f"""<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">
  <channel>
    <title>Postilaatikko</title>
    <item>
      <title>Postilaatikko {escape(version)}</title>
      <pubDate>{escape(pub_date)}</pubDate>
      <sparkle:version>{escape(version)}</sparkle:version>
      <sparkle:shortVersionString>{escape(version)}</sparkle:shortVersionString>
      <sparkle:minimumSystemVersion>{escape(minimum_system)}</sparkle:minimumSystemVersion>
      <sparkle:releaseNotesLink>{escape(notes_url)}</sparkle:releaseNotesLink>
      <enclosure url={quoteattr(url)} length="{length}" type="application/octet-stream" sparkle:edSignature={quoteattr(signature)} />
    </item>
  </channel>
</rss>
"""


def main(argv: list[str]) -> int:
    if len(argv) != 5:
        print(__doc__, file=sys.stderr)
        return 2
    version, url, notes_url, minimum_system = argv[1:]
    signature, length = parse_sign_update(sys.stdin.read())
    sys.stdout.write(appcast(version=version, url=url, length=length, signature=signature,
                             pub_date=formatdate(usegmt=True), notes_url=notes_url,
                             minimum_system=minimum_system))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
