"""MP2 Task 2 (spec R4/R5, AC4/AC6): deterministic manifest and installed-client identity.

Stdlib only, with no runner imports: the runner bootstrap imports this before any collaborator. A digest
describes bytes — never Git state, timestamps, modes or the source-root pathname. `installed_identity` is a
helper that returns an optional identity triple for a client whose package root equals the wrapper's
exported `REPO`, and may raise `IdentityError`. Under MP2 revision 4 the triple is only compared locally:
the notice caller (`seat_runner.installed_build`) catches the failure and prints no notice, so an identity
failure never fails a command, and nothing here sends the triple in a request.
"""
import hashlib
import os

MANIFEST_VERSION = b"anjir-code-v1\0"
PACKAGE_DIR = "anjirlib"
RUNTIME_SUFFIXES = (".py", ".json", ".toml", ".c", ".h")
EXTRA_INPUTS = ("scripts/capacity.sh", "scripts/quota_lib.py")


class ManifestError(RuntimeError):
    """An included input or traversed package directory is unreadable, symlinked or unstable."""


class IdentityError(ManifestError):
    """A qualifying client cannot produce its identity; the notice caller catches this and prints no notice."""


def _included(name):
    return name.endswith(RUNTIME_SUFFIXES)


def _read(root, rel):
    full = os.path.join(root, *rel.split("/"))
    try:
        with open(full, "rb") as handle:
            return handle.read()
    except OSError as exc:
        raise ManifestError(f"unreadable manifest input {rel}: {exc}") from exc


def _scan(root, rel_dir, entries):
    """Recursively collect included runtime-class files below one directory of the package tree."""
    full_dir = os.path.join(root, *rel_dir.split("/"))
    try:
        names = sorted(os.listdir(full_dir))
    except OSError as exc:
        raise ManifestError(f"unreadable package directory {rel_dir}: {exc}") from exc
    for name in names:
        if name.startswith(".") or name == "__pycache__":
            continue  # ignored by name before their file type is checked
        rel = rel_dir + "/" + name
        full = os.path.join(full_dir, name)
        if os.path.islink(full):
            if os.path.isdir(full):
                raise ManifestError(f"symlinked package directory {rel}")
            if _included(name):
                raise ManifestError(f"symlinked manifest input {rel}")
            continue  # an ignored lock or backup symlink is not an input
        if os.path.isdir(full):
            _scan(root, rel, entries)
        elif os.path.isfile(full) and _included(name):
            entries.append((rel, _read(root, rel)))
        # Any other file type is not a runtime input and is skipped without being read.


def manifest_entries(source_root):
    """The deployed inputs of the package at `source_root`, as sorted (relative path, exact bytes)."""
    root = os.path.realpath(os.path.abspath(source_root))
    if not os.path.isdir(root):
        raise ManifestError(f"source root is not a directory: {source_root!r}")
    package = os.path.join(root, PACKAGE_DIR)
    if os.path.islink(package) or not os.path.isdir(package):
        raise ManifestError(f"missing or symlinked package directory {PACKAGE_DIR}")
    entries = []
    _scan(root, PACKAGE_DIR, entries)
    for rel in EXTRA_INPUTS:
        full = os.path.join(root, *rel.split("/"))
        if os.path.islink(full) or not os.path.isfile(full):
            raise ManifestError(f"missing or symlinked required input {rel}")
        entries.append((rel, _read(root, rel)))
    entries.sort(key=lambda entry: entry[0].encode("utf-8"))
    return tuple(entries)


def manifest_digest(entries):
    """Lowercase SHA-256 over the frozen `anjir-code-v1` framing of an ordered entry sequence."""
    digest = hashlib.sha256()
    digest.update(MANIFEST_VERSION)
    for path, content in entries:
        encoded = path.encode("utf-8")
        digest.update(len(encoded).to_bytes(8, "big"))
        digest.update(encoded)
        digest.update(len(content).to_bytes(8, "big"))
        digest.update(content)
    return digest.hexdigest()


def code_digest(source_root):
    """Manifest `source_root` twice and hash only if the repeated inventory and bytes agree."""
    first = manifest_entries(source_root)
    second = manifest_entries(source_root)
    if first != second:
        raise ManifestError(f"unstable manifest for {source_root!r}: repeated reads differ")
    return manifest_digest(first)


def _canonical_dir(path):
    """`realpath(abspath(path))` for an existing directory, else None (no prefix or string matching)."""
    if not isinstance(path, str) or not path or "\0" in path:
        return None
    absolute = os.path.abspath(path)
    if not os.path.isdir(absolute):
        return None
    return os.path.realpath(absolute)


def installed_identity(package_root, repo, python):
    """The optional all-or-none identity triple for a qualifying installed client.

    `package_root` is the parent of the imported `anjirlib` directory, never cwd. `repo` is the
    wrapper-exported `REPO` value as found in the environment. An absent, empty, relative or unequal
    marker returns `{}`. Once the marker qualifies, a broken digest or malformed interpreter raises
    `IdentityError`. The helper itself neither exits nor sends anything: its notice caller,
    `seat_runner.installed_build`, catches `IdentityError` and returns no notice, so the failure is swallowed
    and no command fails locally because of it.
    """
    root = _canonical_dir(package_root)
    if root is None:
        raise IdentityError(f"identity: package root is not an existing directory: {package_root!r}")
    marker = None
    if isinstance(repo, str) and repo and "\0" not in repo and os.path.isabs(repo):
        marker = _canonical_dir(repo)
    if marker is None or marker != root:
        return {}
    if not isinstance(python, str) or not python or "\0" in python or not os.path.isabs(python):
        raise IdentityError(f"identity: interpreter is not an absolute pathname: {python!r}")
    try:
        digest = code_digest(root)
    except ManifestError as exc:
        raise IdentityError(f"identity: cannot compute code digest for {root}: {exc}") from exc
    return {"code_digest": digest, "source_root": root, "python": python}
