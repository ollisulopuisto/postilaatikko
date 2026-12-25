"""Apply direction A before signing/notarizing a DMG. macOS system tools only."""

from __future__ import annotations

import argparse
import errno
import os
import plistlib
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

# Finder owns both real icons and their labels. None are painted into welcome.png.
APPLESCRIPT = """on run argv
    set rootPath to item 1 of argv
    set appName to item 2 of argv
    tell application "Finder"
        set rootFolder to POSIX file rootPath as alias
        open rootFolder
        set w to container window of rootFolder
        set current view of w to icon view
        set toolbar visible of w to false
        set statusbar visible of w to false
        set bounds of w to {80, 80, 855, 620}
        set opts to icon view options of w
        set arrangement of opts to not arranged
        set icon size of opts to 128
        set text size of opts to 16
        -- Preserve a matching colour if Finder uses it beyond the picture.
        -- The large picture, not this fallback, is the primary coverage method.
        set background color of opts to {5911, 6682, 8224}
        set picturePath to rootPath & "/.background/welcome.png"
        set background picture of opts to POSIX file picturePath
        set position of item appName of rootFolder to {199, 247}
        set position of item "Applications" of rootFolder to {576, 247}
        close w
        open rootFolder
        delay 2
        set bounds of container window of rootFolder to {80, 80, 855, 620}
        update rootFolder without registering applications
        delay 3
        close container window of rootFolder
    end tell
end run
"""


def run(*args: str) -> bytes:
    executables = {
        "hdiutil": "/usr/bin/hdiutil",
        "osascript": "/usr/bin/osascript",
        "sync": "/bin/sync",
    }
    command = [executables[args[0]], *args[1:]]
    # Fixed system executable, owned flags and paths, never a shell command.
    return subprocess.check_output(command, stderr=subprocess.STDOUT)


def is_mounted(mounted: Path) -> bool:
    info = plistlib.loads(run("hdiutil", "info", "-plist"))
    return any(
        e.get("mount-point") == str(mounted)
        for image in info.get("images", [])
        for e in image.get("system-entities", [])
    )


# Seconds between detach attempts: 75 s in all.
BUSY_WAITS = (1, 2, 4, 8, 15, 15, 15, 15)


def attached_device(image: Path) -> str | None:
    """The disk an image is attached as, even with its volume unmounted."""
    info = plistlib.loads(run("hdiutil", "info", "-plist"))
    for entry in info.get("images", []):
        if os.path.realpath(entry.get("image-path", "")) == os.path.realpath(image):
            devices = [
                e["dev-entry"]
                for e in entry.get("system-entities", [])
                if e.get("dev-entry")
            ]
            return min(devices, key=len) if devices else None
    return None


def detach(mounted: Path, image: Path) -> None:
    """Detach, waiting out a busy volume and tolerating one already gone.

    On CI runners Finder or Spotlight can hold the volume for a while after the
    layout step, so a busy answer is retried. The volume can also disappear
    before the detach. That is fine once hdiutil confirms that neither the mount
    point nor the image's disk is attached; a disk left behind would still hold
    the image open, so it is detached by name. A volume that stays busy is never forced: that and any
    other failure stay a hard error.
    """
    target = str(mounted)
    for wait in (*BUSY_WAITS, None):
        try:
            run("hdiutil", "detach", target)
            return
        except subprocess.CalledProcessError as exc:
            # Judge by what is attached and the exit code: hdiutil's text follows
            # the system language.
            still_mounted = is_mounted(mounted)
            device = None if still_mounted else attached_device(image)
            if not still_mounted and device is None:
                print(f"Mount already detached: {mounted.name}")
                return
            if wait is None or (still_mounted and exc.returncode != errno.EBUSY):
                raise
            target = device or str(mounted)
            print(f"Volume is busy; trying to detach again in {wait} s")
            time.sleep(wait)


def restyle(image: Path, app_name: str, background: Path) -> None:
    if sys.platform != "darwin":
        raise RuntimeError("Finder DMG styling requires macOS; no image was changed")
    image = image.resolve(strict=True)
    background = background.resolve(strict=True)
    if Path(app_name).name != app_name or not app_name.endswith(".app"):
        raise ValueError("Expected the exact top-level .app filename")
    # A sibling temporary directory makes final replacement atomic. A failure at
    # any earlier stage leaves the original DMG intact, including its signature.
    with tempfile.TemporaryDirectory(prefix=".dmg-welcome-", dir=image.parent) as td:
        work = Path(td)
        writable = work / "writable.dmg"
        mounted = work / "mounted"
        mounted.mkdir()
        print(
            run(
                "hdiutil", "convert", str(image), "-format", "UDRW", "-o", str(writable)
            ).decode()
        )
        attached = False
        try:
            result = plistlib.loads(
                run(
                    "hdiutil",
                    "attach",
                    str(writable),
                    "-readwrite",
                    "-nobrowse",
                    "-noautoopen",
                    "-mountpoint",
                    str(mounted),
                    "-plist",
                )
            )
            attached = True
            if not any(
                e.get("mount-point") == str(mounted)
                for e in result.get("system-entities", [])
            ):
                raise RuntimeError("hdiutil did not mount the requested image")
            if not (mounted / app_name).is_dir():
                raise RuntimeError(f"Mounted image is missing {app_name}")
            applications = mounted / "Applications"
            if applications.is_symlink():
                if os.readlink(applications) != "/Applications":
                    raise RuntimeError("Unexpected Applications link target")
            elif applications.exists():
                raise RuntimeError(
                    "Applications exists but is not the expected symlink"
                )
            else:
                applications.symlink_to("/Applications")
            extras = [
                p.name
                for p in mounted.iterdir()
                if not p.name.startswith(".")
                and p.name not in (app_name, "Applications")
            ]
            if extras:
                raise RuntimeError(
                    f"Unexpected visible payload files need an explicit layout: {extras}"
                )
            bg_dir = mounted / ".background"
            if bg_dir.is_symlink():
                raise RuntimeError("Refusing a symlinked background directory")
            bg_dir.mkdir(exist_ok=True)
            picture = bg_dir / "welcome.png"
            if picture.is_symlink():
                raise RuntimeError("Refusing a symlinked background image")
            shutil.copyfile(background, picture)
            script = work / "layout.applescript"
            script.write_text(APPLESCRIPT)
            print(run("osascript", str(script), str(mounted), app_name).decode())
            ds_store = mounted / ".DS_Store"
            if not ds_store.is_file() or ds_store.stat().st_size == 0:
                raise RuntimeError("Finder did not save the layout")
            run("sync")
            detach(mounted, writable)
            attached = False
            final = work / "styled.dmg"
            print(
                run(
                    "hdiutil",
                    "convert",
                    str(writable),
                    "-format",
                    # LZMA: about a fifth smaller than zlib. Needs macOS
                    # 10.15, which the Go runtime in the app needs anyway.
                    "ULMO",
                    "-o",
                    str(final),
                ).decode()
            )
            print(run("hdiutil", "verify", str(final)).decode())
            os.replace(final, image)
        finally:
            if attached:
                # Do not force-detach a possibly busy disk. Failure is visible.
                detach(mounted, writable)
    print(f"DMG welcome layout saved: {image.name}; sign/notarize only after this step")
    if (
        os.environ.get("DMG_WELCOME_CAPTURE_LOG") == "1"
        and os.environ.get("GITHUB_ACTIONS") == "true"
    ):
        # Evidence runs after atomic replacement, outside the packaging transaction.
        from capture import capture_image

        try:
            capture_image(image)
        except (OSError, RuntimeError, subprocess.SubprocessError) as exc:
            print(f"DMG_WELCOME_CAPTURE_UNAVAILABLE: {exc}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", type=Path)
    parser.add_argument("app_name")
    parser.add_argument("background", type=Path)
    args = parser.parse_args()
    try:
        restyle(args.image, args.app_name, args.background)
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        if isinstance(exc, subprocess.CalledProcessError):
            print(exc.output.decode(errors="replace"), file=sys.stderr)
        parser.exit(1, f"DMG styling failed: {exc}\n")


if __name__ == "__main__":
    main()
