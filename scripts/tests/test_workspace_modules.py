"""Exercise workspace verification with real Go and unpublished source packages."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import workspace_modules


class WorkspaceModulesTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="workspace modules ")
        self.addCleanup(self.temporary.cleanup)
        self.directory = Path(self.temporary.name)
        self.root = self.directory / "consumer"
        self.source = self.directory / "dependency"
        self.root.mkdir()
        self.source.mkdir()
        self.env = patch.dict(os.environ, {"GOFLAGS": "", "GOENV": "off", "GOPROXY": "off"})
        self.env.start()
        self.addCleanup(self.env.stop)
        self.go = os.environ.get("GO", "go")
        self.module = "example.org/dependency"
        (self.source / "go.mod").write_text(f"module {self.module}\n\ngo 1.20\n")
        package = self.source / "unpublished"
        package.mkdir()
        (package / "value.go").write_text("package unpublished\n\nconst Value = 42\n")
        (self.root / "go.mod").write_text(
            f"module example.org/consumer\n\ngo 1.20\n\nrequire {self.module} v0.1.0\n"
        )
        (self.root / "consumer.go").write_text(
            f'package consumer\n\nimport "{self.module}/unpublished"\n\nvar Value = unpublished.Value\n'
        )
        self.work = self.directory / "go.work"
        subprocess.run([self.go, "work", "init", str(self.root), str(self.source)],
                       cwd=self.directory, env=dict(os.environ, GOWORK="off"),
                       check=True, capture_output=True)

    def snapshot(self):
        return {path.relative_to(self.directory): path.read_bytes()
                for path in self.directory.rglob("*") if path.is_file()}

    def test_unpublished_source_checks_without_changing_inputs(self):
        before = self.snapshot()
        workspace_modules.check(self.root, self.work)
        self.assertEqual(before, self.snapshot())

    def test_stale_requirement_fails_without_changing_inputs(self):
        with (self.root / "go.mod").open("a") as module:
            module.write("\nrequire example.org/unused v0.1.0\n")
        before = self.snapshot()
        with self.assertRaisesRegex(ValueError, "not tidy"):
            workspace_modules.check(self.root, self.work)
        self.assertEqual(before, self.snapshot())

    def test_stale_external_checksum_is_not_hidden(self):
        (self.root / "go.sum").write_text("example.org/unused v1.0.0 h1:invalid\n")
        before = self.snapshot()
        with self.assertRaisesRegex(ValueError, "go.sum is not tidy"):
            workspace_modules.check(self.root, self.work)
        self.assertEqual(before, self.snapshot())

    def test_write_tidies_without_persisting_source_replacements(self):
        with (self.root / "go.mod").open("a") as module:
            module.write("\nrequire example.org/unused v0.1.0\n")
        workspace_modules.check(self.root, self.work, write=True)
        actual = (self.root / "go.mod").read_text()
        self.assertNotIn("unused", actual)
        self.assertNotIn("replace", actual)
        self.assertIn(f"{self.module} v0.1.0", actual)
        workspace_modules.check(self.root, self.work)

    def test_checksum_merge_preserves_go_semantic_version_order(self):
        external = "example.org/a v1.7.1/go.mod h1:old\nexample.org/a v1.11.1 h1:new\n"
        local = ["example.org/zero v0.1.0 h1:local", "example.org/zero v0.1.0/go.mod h1:mod"]
        self.assertEqual(external + "\n".join(local) + "\n",
                         workspace_modules.merge_checksums(external, local))

    def test_flags_are_rejected_before_module_access(self):
        with patch.dict(os.environ, {"GOFLAGS": "-mod=mod"}):
            with self.assertRaisesRegex(ValueError, "GOFLAGS"):
                workspace_modules.check(self.root, self.work)

    def test_unselected_module_is_rejected(self):
        outsider = self.directory / "outsider"
        outsider.mkdir()
        (outsider / "go.mod").write_text("module example.org/outsider\n\ngo 1.20\n")
        with self.assertRaisesRegex(ValueError, "selected"):
            workspace_modules.check(outsider, self.work)

    def test_selected_module_replacements_are_not_silently_ignored(self):
        subprocess.run([self.go, "mod", "edit", "-replace=example.org/other=example.org/replacement@v1.0.0"],
                       cwd=self.source, env=dict(os.environ, GOWORK="off"), check=True, capture_output=True)
        before = self.snapshot()
        with self.assertRaisesRegex(ValueError, "replacements"):
            workspace_modules.check(self.root, self.work)
        self.assertEqual(before, self.snapshot())

    def test_workspace_replacements_require_explicit_support(self):
        subprocess.run([self.go, "work", "edit", f"-replace=example.org/other={self.source}"],
                       cwd=self.directory, env=dict(os.environ, GOWORK=str(self.work)),
                       check=True, capture_output=True)
        with self.assertRaisesRegex(ValueError, "replacements"):
            workspace_modules.check(self.root, self.work)


if __name__ == "__main__":
    unittest.main()
