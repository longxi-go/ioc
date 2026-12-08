"""Verify nested modules against checkout source in a disposable copy."""

import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from go_environment import verification_environment
from go_module import read_module
from workspace_modules import workspace_sources

MODULE_DIRECTORIES = ("adaptors/gin", "examples/gin", "examples/coffee")
GENERATED_MODULE_DIRECTORIES = ("examples/gin", "examples/coffee")
COPY_EXCLUSIONS = (".git", ".tmp", ".codex", ".superpowers", ".venv", "__pycache__",
                   "node_modules", "site", "bin", "coverage.out")


def run(command: list[str], directory: Path, env: dict) -> None:
    """Preserve the failing command and its diagnostics for CI."""
    print(f"[{directory.name}] {' '.join(command)}", flush=True)
    result = subprocess.run(command, cwd=directory, env=env, check=False)
    if result.returncode:
        raise ValueError(f"Nested module command failed ({result.returncode}): {' '.join(command)}")


def metadata_without_replacements(path: Path) -> dict:
    metadata = read_module(path)
    metadata.pop("Replace", None)
    return metadata


def external_checksums(path: Path, modules: set[str]) -> list[str]:
    if not path.exists():
        return []
    return [line for line in path.read_text().splitlines()
            if line.strip() and line.split()[0] not in modules]


def check(root: Path, mode: str, *, paths: tuple[str, ...] = MODULE_DIRECTORIES,
          workspace: Path | None = None) -> None:
    """Use local replacements only in the copy; original modules remain immutable."""
    env = verification_environment()
    root = root.resolve()
    go = env.get("GO", "go")
    # 1. Validate source selections before copying; tracked replacements must
    # never become an implicit substitute for the dependency graph under review.
    sources = workspace_sources(workspace, env) if workspace else {}
    selected = ("",) + paths
    names = {}
    for relative in selected:
        metadata = read_module(root / relative / "go.mod")
        if metadata.get("Replace"):
            raise ValueError(f"Tracked module {relative or '.'} must not use replacements")
        names[relative] = metadata["Module"]["Path"]
    # 2. Redirect all repository-local modules to one disposable source copy.
    # Nested generators and tidy may write there without touching the checkout.
    with tempfile.TemporaryDirectory(prefix="ioc-check-modules-") as temporary:
        source = Path(temporary) / "source"
        shutil.copytree(root, source, ignore=shutil.ignore_patterns(*COPY_EXCLUSIONS), symlinks=True)
        targets = dict(sources)
        for relative, name in names.items():
            if workspace and sources.get(name) != (root / relative).resolve():
                raise ValueError(f"Module must be selected by the workspace: {root / relative}")
            targets[name] = source / relative
        for relative in selected:
            directory = source / relative
            arguments = [f"-replace={name}={target}" for name, target in sorted(targets.items())
                         if name != names[relative]]
            if arguments:
                run([go, "mod", "edit", *arguments], directory, env)
        private_workspace = None
        if workspace:
            run([go, "work", "init", *(str(path) for path in targets.values())], Path(temporary), env)
            private_workspace = Path(temporary) / "go.work"
            env = dict(env, IOC_TEST_WORKSPACE=str(private_workspace))
        # 3. Compare metadata around tidy before running each requested gate.
        # Source-selected archive hashes are excluded; external hashes stay checked.
        for relative in paths:
            directory = source / relative
            before = metadata_without_replacements(directory / "go.mod")
            checksums = external_checksums(directory / "go.sum", set(targets))
            run([go, "mod", "tidy"], directory, env)
            if metadata_without_replacements(directory / "go.mod") != before:
                raise ValueError(f"{relative}/go.mod is not tidy against checkout dependencies")
            if external_checksums(directory / "go.sum", set(targets)) != checksums:
                raise ValueError(f"{relative}/go.sum is not tidy against checkout dependencies")
            # Tidy may leave ordering untouched when the checksum set is unchanged.
            run([go, "mod", "tidy", "-diff"], directory, env)
            run([go, "mod", "verify"], directory, env)
            if mode == "verify":
                continue
            run([go, "vet", "./..."], directory, env)
            run([go, "test", "-cover", "./..."], directory, env)
            if mode == "quality":
                run([go, "test", "-race", "-shuffle=on", "./..."], directory, env)
                linter = env.get("GOLANGCI_LINT", "golangci-lint")
                run([linter, "run", "--config", str(source / ".golangci.yml"), "--timeout=10m"], directory, env)
                if relative in GENERATED_MODULE_DIRECTORIES:
                    run(["make", "check-generated", *([f"WORKSPACE={private_workspace}"] if private_workspace else [])], directory, env)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--mode", choices=("verify", "compatibility", "quality"), default="quality")
    parser.add_argument("--workspace", type=Path, help="Select local dependency source modules explicitly")
    args = parser.parse_args()
    try:
        check(args.root, args.mode, workspace=args.workspace)
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
