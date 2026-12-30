"""Offline build and side-by-side installation for Wine Stable 11.0_1."""
import argparse
import ctypes
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

SOURCE = "f09e8153aa46a581d2b56a5b1363b04832070b9409d9244a68cf482b243ff14a"
TOOLS = "b4351e7d29b9b0a706802a29e9006b0c617e06608d8d781d521d463c783bf46c"
ORIGINAL = "cbbf4d054d5488e19d82ea24e7c280c3408ee43b00fce708d1b559acada9d21e"
PATCHED = "2ba44afd0b40c211f4934a43adb1c814a027fe97cd2271894a6743cd08974a78"
LOADER = "bad3b6126b6612680e26302c0e0b7e56d6c7036eac9bf6313878bdd9039b003f"
DLL = Path("lib/wine/x86_64-windows/wow64cpu.dll")
BUILD = Path(__file__).resolve().with_name("build-wine32.sh")


def check(path, expected):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    if digest.hexdigest() != expected:
        raise ValueError(f"{path.name} SHA-256 不匹配，实际为 {digest.hexdigest()}")


def verify(root, expected):
    if root.is_symlink():
        raise ValueError("运行环境不能是符号链接")
    for rel in (Path("bin/wine"), DLL, Path("lib/wine/i386-windows/ntdll.dll")):
        path = root / rel
        if not path.is_file() or path.resolve() != root.resolve() / rel:
            raise ValueError(f"缺少常规文件或路径含链接 {path}")
    if not os.access(root / "bin/wine", os.X_OK):
        raise ValueError("Wine 缺少执行权限")
    check(root / "bin/wine", LOADER)
    check(root / DLL, expected)


def build(tmp, source, tools):
    for archive, digest, name in [(source, SOURCE, "src"), (tools, TOOLS, "llvm")]:
        packed = tmp / (name + ".tar")
        shutil.copyfile(archive, packed)
        check(packed, digest)
        dest = tmp / name
        dest.mkdir()
        subprocess.run(["/usr/bin/tar", "-xf", packed, "--strip-components=1", "-C", dest], check=True)
    subprocess.run(["/bin/bash", BUILD], cwd=tmp, check=True)
    dll = tmp / "out/wow64cpu.dll"
    # Same 32-byte DOS stub marker as winebuild --builtin (tools/winebuild/spec32.c).
    with dll.open("r+b") as f:
        header = f.read(64)
        if header[:2] != b"MZ" or int.from_bytes(header[60:], "little") < 96:
            raise ValueError("无法写入 Wine 内建标记")
        f.write(b"Wine builtin DLL".ljust(32, b"\0"))
    check(dll, PATCHED)
    return dll


def publish(stage, target):
    # Darwin renamex_np(RENAME_EXCL) also refuses empty directories and dangling links.
    rename = ctypes.CDLL(None, use_errno=True).renamex_np
    if rename(os.fsencode(stage), os.fsencode(target), 0x4):
        err = ctypes.get_errno()
        raise OSError(err, os.strerror(err), target)


def install(target, app, source, tools):
    if os.path.lexists(target):
        raise ValueError("目标已存在，请先执行 verify。不会覆盖现有环境")
    root = app / "Contents/Resources/wine"
    verify(root, ORIGINAL)
    with tempfile.TemporaryDirectory() as work:
        dll = build(Path(work), source, tools)
        target.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=target.parent) as staging:
            stage = Path(staging) / "wine"
            shutil.copytree(root, stage, symlinks=True)
            verify(stage, ORIGINAL)
            (stage / DLL).unlink()
            shutil.copyfile(dll, stage / DLL)
            verify(stage, PATCHED)
            publish(stage, target)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    setup = commands.add_parser("install")
    for arg in ("app", "source", "tools"):
        setup.add_argument(arg, type=Path)
    commands.add_parser("verify")
    commands.add_parser("disable")
    args = parser.parse_args()
    base = Path.home() / "Library/Application Support/Komorebi"
    target = base / "Runtimes/wow32"
    if base.is_symlink() or target.parent.is_symlink():
        raise ValueError("不支持链接的应用数据或运行环境目录")
    if args.action == "install":
        install(target, args.app, args.source, args.tools)
    verify(target, PATCHED)
    if args.action == "disable":
        backup = target.with_name("wow32.disabled")
        publish(target, backup)
        print("已保留副本", backup)
    else:
        print("已验证", target, PATCHED)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error))
