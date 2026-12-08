import hashlib
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from fetch_release import fetch
from sync_docs_from_manifest import validate_release_tag


class ReleaseVersionTest(unittest.TestCase):
    def test_supported_tags(self):
        for tag in ("v1.9.16", "v2.0.0", "v2.0.0-rc.1", "v2.0.0-rc.2", "v2.0.0-alpha.0", "v2.0.0-beta.2"):
            with self.subTest(tag=tag):
                self.assertEqual(validate_release_tag(tag), tag[1:])

    def test_invalid_tags(self):
        for tag in ("v2", "v2.0", "v02.0.0", "v2.0.0-rc.01", "v2.0.0-rc..1",
                    "v2.0.0-rc/1", "v2.0.0-../../one", "v2.0.0;true", "v2.0.0-rc_1", "v2.0.0\n"):
            with self.subTest(tag=tag):
                with self.assertRaisesRegex(ValueError, "invalid SemVer"):
                    validate_release_tag(tag)

    def test_project_policy_is_narrower_than_semver(self):
        for tag in ("v2.0.0+ci", "v2.0.0-preview.1", "v2.0.0-rc"):
            with self.subTest(tag=tag):
                with self.assertRaisesRegex(ValueError, "release tags support"):
                    validate_release_tag(tag)

    def test_explicit_selection_and_tamper_rejection(self):
        with TemporaryDirectory() as folder:
            root = Path(folder)
            assets = root / "assets"
            assets.mkdir()
            archive = assets / "garuda-v2.0.0-rc.1-linux-amd64.tar.gz"
            archive.write_bytes(b"candidate archive fixture")
            good = hashlib.sha256(archive.read_bytes()).hexdigest()
            manifest = assets / "SHA256SUMS.txt"
            manifest.write_text(f"{good}  {archive.name}\n")
            selected = fetch("v2.0.0-rc.1", "linux", "amd64", root / "ok", assets)
            self.assertEqual(selected.read_bytes(), archive.read_bytes())
            archive.write_bytes(b"tampered artifact")
            with self.assertRaisesRegex(ValueError, "mismatch"):
                fetch("v2.0.0-rc.1", "linux", "amd64", root / "bad", assets)
            self.assertFalse((root / "bad" / archive.name).exists())


if __name__ == "__main__":
    unittest.main()
