import base64
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import sparkle_public_key  # noqa: E402

# RFC 8032 section 7.1, TEST 1.
SEED = bytes.fromhex("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
PUBLIC = bytes.fromhex("d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")


class SparklePublicKeyTest(unittest.TestCase):
    def test_seed_gives_the_rfc_8032_public_key(self):
        self.assertEqual(sparkle_public_key.public_key(base64.b64encode(SEED).decode()), base64.b64encode(PUBLIC).decode())

    def test_64_and_96_byte_exports_carry_the_public_half(self):
        for raw in (SEED + PUBLIC, bytes(32) + SEED + PUBLIC):
            self.assertEqual(sparkle_public_key.public_key(base64.b64encode(raw).decode()), base64.b64encode(PUBLIC).decode())

    def test_other_input_is_refused(self):
        for bad in ("", "not base64!", base64.b64encode(bytes(31)).decode()):
            with self.assertRaises(SystemExit):
                sparkle_public_key.public_key(bad)


if __name__ == "__main__":
    unittest.main()
