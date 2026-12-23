#!/usr/bin/env python3
"""Writes the Sparkle appcast for one architecture of a published release.

The release workflow signs each notarized DMG with Sparkle's sign_update
(EdDSA, key from the SPARKLE_ED_PRIVATE_KEY secret) and attaches
appcast-<arch>.xml to the release. The app reads it from
releases/latest/download/, so only published releases reach users.

The update window shows the notes in the feed itself, taken from CHANGELOG.md.
A releaseNotesLink would make it load the whole GitHub release page.

Usage: make_appcast.py VERSION DMG_URL NOTES_URL MIN_SYSTEM < sign_update output
"""
import re
import sys
from email.utils import formatdate
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr

_SIGN_UPDATE = re.compile(r'sparkle:edSignature="([A-Za-z0-9+/=]+)"\s+length="(\d+)"')


def parse_sign_update(output: str) -> tuple[str, int]:
    """Returns (signature, length) from sign_update's output."""
    match = _SIGN_UPDATE.search(output)
    if not match:
        raise ValueError("sign_update gave no signature: " + output.strip()[:200])
    return match.group(1), int(match.group(2))

_CHANGELOG = Path(__file__).resolve().parents[1] / "CHANGELOG.md"
_VERSION_HEADING = re.compile(r"^## Postilaatikko (\S+)[^\n]*\n", re.M)
# Enough for someone who skipped a few weeks of releases.
_MAX_VERSIONS = 20
# Sparkle marks the heading of the installed version, so the window shows only
# what is new since then. Sparkle's own style sheet sets the dark colours.
_STYLE = """<style>
body{font:13px/1.45 -apple-system,sans-serif;margin:12px 16px}
h2{font-size:15px;margin:18px 0 6px}h2:first-of-type{margin-top:0}h3{font-size:13px;margin:12px 0 4px}
ul{margin:0;padding-left:18px}li{margin:0 0 6px}code{font:12px ui-monospace,Menlo,monospace}
.sparkle-installed-version,.sparkle-installed-version ~ *{display:none}
</style>"""


def _inline(text: str) -> str:
    text = escape(text)
    text = re.sub(r"`([^`]+)`", r"<code>\1</code>", text)
    text = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", text)
    return re.sub(r"\[([^\]]+)\]\([^)\s]+\)", r"\1", text)


def _section(markdown: str) -> str:
    blocks: list[tuple[str, str]] = []
    joined = False  # an indented or plain line continues the one before it
    for line in markdown.splitlines():
        text = line.strip()
        if not text:
            joined = False
        elif text.startswith("### "):
            blocks.append(("h3", text[4:]))
            joined = False
        elif text.startswith(("- ", "* ")):
            blocks.append(("li", text[2:]))
            joined = True
        elif joined:
            blocks[-1] = (blocks[-1][0], blocks[-1][1] + " " + text)
        else:
            blocks.append(("p", text))
            joined = True
    html = "".join(f"<{tag}>{_inline(text)}</{tag}>" for tag, text in blocks)
    return re.sub(r"(?:<li>.*?</li>)+", lambda items: f"<ul>{items[0]}</ul>", html)


def release_notes(changelog: str, version: str) -> str:
    """HTML of the version's notes, followed by those of the versions before it."""
    parts = _VERSION_HEADING.split(changelog)
    sections = list(zip(parts[1::2], parts[2::2]))
    start = next((i for i, (name, _) in enumerate(sections) if name == version), None)
    if start is None or not sections[start][1].strip():
        raise ValueError(f"CHANGELOG.md has no notes for {version}")
    return _STYLE + "".join(
        f"<h2 data-sparkle-version={quoteattr(name)}>{escape(name)}</h2>{_section(body)}"
        for name, body in sections[start:start + _MAX_VERSIONS])


def appcast(*, version: str, url: str, length: int, signature: str, pub_date: str,
            notes_url: str, notes_html: str, minimum_system: str) -> str:
    notes = notes_html.replace("]]>", "]]]]><![CDATA[>")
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
      <description><![CDATA[{notes}]]></description>
      <sparkle:fullReleaseNotesLink>{escape(notes_url)}</sparkle:fullReleaseNotesLink>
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
                             notes_html=release_notes(_CHANGELOG.read_text(encoding="utf-8"), version),
                             minimum_system=minimum_system))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
