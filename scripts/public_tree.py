"""Inspect the Git index or a Git tree. Never print paths or matching bytes."""
import re
import subprocess
import sys


def git(*args):
    return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL)


def audit(target):
    if target == "--staged":
        tree = git("write-tree").strip().decode("ascii")
    else:
        tree = git("rev-parse", "--verify", "--end-of-options", target + "^{tree}").strip().decode("ascii")
    allowed = re.compile(
        rb"(?:\.gitattributes|\.gitignore|go\.mod|go\.sum|Makefile|LICENSE|[A-Z]+\.md"
        rb"|\.github/(?:workflows/[\w-]+\.yml|[\w-]+\.md)"
        rb"|(?:cmd|internal)/[\w/-]+\.go|host/[\w-]+\.(?:c|h|m)"
        rb"|assets/(?:Info\.plist|[\w-]+\.(?:svg|go))"
        rb"|scripts/[\w-]+\.(?:py|sh)|LICENSES/[\w.-]+"
        rb"|docs/[\w/-]+\.md|compat/reports/(?:\.gitkeep|(?:v|steam-|bgm-)[0-9]+/(?:scan|native|wine)-[a-f0-9]{16}\.json))"
    )
    private = re.compile(
        rb"(?i)(?:/(?:Users|home)/[^/\s]{2,}/|[a-z]:\\+Users\\+[^\\\s]+\\+"
        rb"|-----BEGIN [A-Z ]*PRIVATE KEY-----|github_pat_[a-z0-9_]{20,}|gh[pousr]_[a-z0-9]{25,}"
        rb"|AKIA[A-Z0-9]{16}|https?://[^/\s]+:[^/@\s]+@)"
    )
    entries = git("ls-tree", "-r", "-z", "-l", tree).split(b"\0")
    count = 0
    for i, row in enumerate(entries, start=1):
        if not row:
            continue
        header, path = row.split(b"\t", 1)
        mode, kind, oid, size = header.split()
        allowed_mode = mode == b"100644" or (mode == b"100755" and path.startswith(b"scripts/"))
        if not allowed.fullmatch(path) or not allowed_mode or kind != b"blob" or int(size) > 512 * 1024:
            raise ValueError(f"Entry {i} has an unexpected path, type, mode or size")
        data = git("cat-file", "blob", oid.decode("ascii"))
        if b"\x00" in data or private.search(data):
            raise ValueError(f"Entry {i} contains binary data or a possible private value")
        data.decode("utf-8")
        count += 1
    if not count:
        raise ValueError("Nothing to audit")
    print(f"Public tree checked · {count} text files")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("Usage: python3 scripts/public_tree.py --staged|HEAD|COMMIT")
    try:
        audit(sys.argv[1])
    except (UnicodeError, subprocess.CalledProcessError):
        sys.exit("Failed to inspect a UTF-8 Git tree")
    except ValueError as exc:
        sys.exit(str(exc))
