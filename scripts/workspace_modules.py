"""Check module metadata against explicitly selected workspace source dependencies."""

import argparse
from contextlib import contextmanager
import difflib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from go_environment import verification_environment
from go_module import read_module


def run(command: list[str], root: Path, env: dict) -> None:
    """Retain Go diagnostics when source metadata cannot be resolved."""
    result = subprocess.run(command, cwd=root, env=env, capture_output=True, text=True, check=False)
    if result.returncode:
        raise ValueError(f"{' '.join(command)} failed:\n{result.stdout}{result.stderr}")


def workspace_sources(workspace: Path, env: dict) -> dict[str, Path]:
    """Read source selections without modifying the workspace or resolving versions."""
    workspace = workspace.resolve(strict=True)
    result = subprocess.run(
        [env.get("GO", "go"), "work", "edit", "-json", str(workspace)],
        env=env, capture_output=True, text=True, check=True, timeout=30,
    )
    metadata = json.loads(result.stdout)
    if metadata.get("Replace"):
        raise ValueError("Workspace module verification does not support go.work replacements")
    sources = {}
    for entry in metadata.get("Use") or []:
        directory = (workspace.parent / entry["DiskPath"]).resolve(strict=True)
        module = read_module(directory / "go.mod")
        if module.get("Replace"):
            raise ValueError(f"Selected source module contains replacements: {directory}")
        name = module["Module"]["Path"]
        if name in sources:
            raise ValueError(f"Workspace selects module more than once: {name}")
        sources[name] = directory
    if not sources:
        raise ValueError("Workspace has no selected source modules")
    return sources


def external_checksums(path: Path, modules: set[str]) -> str:
    """Ignore only checksums of dependencies replaced by selected local source."""
    if not path.exists():
        return ""
    return "".join(line for line in path.read_text().splitlines(keepends=True)
                   if line.strip() and line.split()[0] not in modules)


def merge_checksums(external: str, selected: list[str]) -> str:
    """Keep Go's version ordering within each module while retaining local hashes."""
    groups = {}
    seen = set()
    for line in external.splitlines() + selected:
        if line in seen:
            continue
        seen.add(line)
        groups.setdefault(line.split()[0], []).append(line)
    lines = [line for name in sorted(groups) for line in groups[name]]
    return "\n".join(lines) + ("\n" if lines else "")


def metadata_without_replacements(path: Path) -> dict:
    metadata = read_module(path)
    metadata.pop("Replace", None)
    return metadata


@contextmanager
def source_module(root: Path, sources: dict[str, Path], env: dict):
    """Use source mappings in a temporary modfile without writing checked-in metadata."""
    metadata = read_module(root / "go.mod")
    if metadata.get("Replace"):
        raise ValueError("Tracked modules must not contain replacements for source verification")
    name = metadata["Module"]["Path"]
    if sources.get(name) != root.resolve():
        raise ValueError(f"Module must be selected by the workspace: {root}")
    with tempfile.TemporaryDirectory(prefix="workspace-module-") as temporary:
        modfile = Path(temporary) / "source.mod"
        shutil.copy2(root / "go.mod", modfile)
        sumfile = modfile.with_suffix(".sum")
        sumfile.write_text(external_checksums(root / "go.sum", set(sources)))
        arguments = [f"-replace={module}={directory}"
                     for module, directory in sorted(sources.items()) if module != name]
        if arguments:
            run([env.get("GO", "go"), "mod", "edit", f"-modfile={modfile}", *arguments], root, env)
        yield modfile


def print_difference(original: Path, updated: Path) -> None:
    before = original.read_text() if original.exists() else ""
    after = updated.read_text() if updated.exists() else ""
    print("".join(difflib.unified_diff(
        before.splitlines(keepends=True), after.splitlines(keepends=True),
        fromfile=str(original), tofile="tidied " + original.name,
    )), end="")


def check(root: Path, workspace: Path | None = None, *, write: bool = False) -> None:
    """Verify published metadata by default; opt into local source explicitly."""
    root = root.resolve(strict=True)
    env = verification_environment()
    go = env.get("GO", "go")
    if workspace is None:
        run([go, "mod", "tidy", *([] if write else ["-diff"])], root, env)
        run([go, "mod", "verify"], root, env)
        return
    # 1. Read explicit workspace selections, then isolate their mappings in a
    # temporary modfile. Neither go.work nor tracked replacements are rewritten.
    sources = workspace_sources(workspace, env)
    selected = set(sources)
    with source_module(root, sources, env) as modfile:
        # 2. Tidy and verify the source graph before comparing or publishing it.
        # Keep external archive checks separate from selected local-module hashes.
        before = metadata_without_replacements(root / "go.mod")
        before_sum = external_checksums(root / "go.sum", selected)
        run([go, "mod", "tidy", f"-modfile={modfile}"], root, env)
        after = metadata_without_replacements(modfile)
        sumfile = modfile.with_suffix(".sum")
        after_sum = external_checksums(sumfile, selected)
        if write:
            # The first tidy validated recorded hashes. Recreate the temporary sum
            # so Go also canonicalizes unchanged entries before they are written.
            sumfile.unlink(missing_ok=True)
            run([go, "mod", "tidy", f"-modfile={modfile}"], root, env)
            after_sum = external_checksums(sumfile, selected)
        run([go, "mod", "tidy", f"-modfile={modfile}", "-diff"], root, env)
        run([go, "mod", "verify", f"-modfile={modfile}"], root, env)
        # 3. Remove temporary source mappings before any optional writeback.
        # Retain local archive hashes because this source-mode check did not use them.
        replacements = read_module(modfile).get("Replace") or []
        if replacements:
            run([go, "mod", "edit", f"-modfile={modfile}", *(
                "-dropreplace=" + replacement["Old"]["Path"] for replacement in replacements
            )], root, env)
        if write:
            shutil.copyfile(modfile, root / "go.mod")
            local_lines = [line for line in (root / "go.sum").read_text().splitlines()
                           if line.strip() and line.split()[0] in selected] if (root / "go.sum").exists() else []
            checksums = merge_checksums(after_sum, local_lines)
            if checksums or (root / "go.sum").exists():
                (root / "go.sum").write_text(checksums)
            return
        if after != before:
            print_difference(root / "go.mod", modfile)
            raise ValueError("go.mod is not tidy against selected workspace dependencies")
        if after_sum != before_sum:
            print_difference(root / "go.sum", sumfile)
            raise ValueError("go.sum is not tidy against selected workspace dependencies")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--workspace", type=Path)
    parser.add_argument("--write", action="store_true", help="Update module metadata without source replacements")
    args = parser.parse_args()
    try:
        check(args.root, args.workspace, write=args.write)
    except (KeyError, ValueError, OSError, subprocess.SubprocessError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
