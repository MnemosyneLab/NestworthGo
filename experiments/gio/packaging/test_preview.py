import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import preview


class PreviewTests(unittest.TestCase):
    def test_mobile_asset_build_requires_generated_entry_and_uses_existing_cache(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            entry = root / "frontend/dist/mobile.html"
            entry.parent.mkdir(parents=True)
            cache = str(root / "existing-cache")
            with patch.object(preview, "REPO", root), \
                    patch.dict(os.environ, {"NESTWORTH_WAILS_GOCACHE": cache}, clear=True), \
                    patch.object(preview.subprocess, "run") as run:
                with self.assertRaises(ValueError):
                    preview.build_mobile_assets()
                entry.write_text("<html>test mobile assets</html>")
                preview.build_mobile_assets()
                self.assertEqual(run.call_args.args[0], ["pnpm", "run", "build"])
                self.assertEqual(run.call_args.kwargs["cwd"], root / "frontend")
                self.assertEqual(run.call_args.kwargs["env"]["NESTWORTH_WAILS_GOCACHE"], cache)

    def test_publication_preserves_unrecognized_and_linked_targets(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            staged = root / "new-package"
            staged.mkdir()
            other = root / "other-app"
            other.mkdir()
            personal = other / "keep"
            personal.write_text("original")
            target = root / preview.NAME
            target.symlink_to(other, target_is_directory=True)
            for destination in [other, target]:
                with self.subTest(destination=destination):
                    with self.assertRaises(ValueError):
                        preview.publish(staged, destination)
                    self.assertEqual(personal.read_text(), "original")
                    self.assertTrue(staged.is_dir())
            self.assertTrue(target.is_symlink())

    def test_publication_exchanges_only_the_recognized_bundle(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            staged, target = root / "new", root / preview.NAME
            staged.mkdir()
            (staged / "version").write_text("one")
            preview.publish(staged, target)
            staged.mkdir()
            (staged / "version").write_text("two")
            with patch.object(preview, "verify_package") as verify:
                preview.publish(staged, target)
            verify.assert_called_once_with(target)
            self.assertEqual((target / "version").read_text(), "two")
            self.assertEqual((staged / "version").read_text(), "one")

    def test_finder_reopens_the_default_app_and_passes_wails_path_overrides(self):
        package = Path("/test/Nestworth Gio.app")
        database, settings = "/test/gio data/nestworth.db", "/test/gio data/settings.json"
        for env, expected in [
            ({}, ["open", package]),
            ({"NESTWORTH_DATABASE_PATH": database}, ["open", "-n", "-a", package, "--env", "NESTWORTH_DATABASE_PATH=" + database]),
            ({"NESTWORTH_DATABASE_PATH": database, "NESTWORTH_SETTINGS_PATH": settings},
             ["open", "-n", "-a", package, "--env", "NESTWORTH_DATABASE_PATH=" + database, "--env", "NESTWORTH_SETTINGS_PATH=" + settings]),
        ]:
            with self.subTest(env=env), patch.dict(os.environ, env, clear=True), \
                    patch.object(preview, "MAC", True), \
                    patch.object(preview.subprocess, "run") as run:
                preview.launch(package)
                run.assert_called_once_with(expected, check=True)
