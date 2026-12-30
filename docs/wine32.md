# 32 位 Wine 兼容环境（实验性）

适用于 Apple Silicon、Rosetta 和 x86 PE32 游戏。只对选择此路线的作品生效。已复现构建的编译器为 Apple clang 17.0.0 (clang-1700.0.13.5)。需 Xcode Command Line Tools、系统 Python 3 和数 GB 临时空间。其他编译器可能生成不同字节，校验失败会停止安装。

## 准备文件

自行从可信来源取得下列版本。保留 macOS 安全检查。脚本离线执行，不下载、不安装系统软件。确认信任来源后再运行，脚本只检查 Wine 的关键组件，不能验证整套应用的来源。

- [Wine Stable 11.0_1](https://github.com/Gcenx/macOS_Wine_builds/releases/download/11.0_1/wine-stable-11.0_1-osx64.tar.xz) 解包得到 Wine Stable.app。发行归档 SHA-256 为 `b50dc50ec7f41d58b115a6b685d4d1315ba3c797bd3aa0f49213f2703cb82388`。
- [Wine 11.0 源码](https://github.com/wine-mirror/wine/archive/refs/tags/wine-11.0.tar.gz) 保存为 `wine-11.0.tar.gz`。使用 GitHub 标签归档。
- [llvm-mingw 20261215](https://github.com/mstorsjo/llvm-mingw/releases/download/20261215/llvm-mingw-20261215-ucrt-macos-universal.tar.xz) 取 macOS universal UCRT 归档。

## 安装和检查

退出木漏日和相关 Wine 进程。在本分支仓库根执行，按实际位置修改三个参数。后两个文件不要解压，脚本会先核对 SHA-256。

```sh
/usr/bin/python3 scripts/wine32.py install \
  "$HOME/Applications/Wine Stable.app" \
  "$HOME/Downloads/wine-11.0.tar.gz" \
  "$HOME/Downloads/llvm-mingw-20261215-ucrt-macos-universal.tar.xz"
/usr/bin/python3 scripts/wine32.py verify
```

脚本在临时目录编译，并在 `~/Library/Application Support/Komorebi/Runtimes/wow32` 安装独立副本。只替换副本的 `lib/wine/x86_64-windows/wow64cpu.dll`。既有目标不会被覆盖。verify 检查启动器及补丁组件的哈希和 32 位 ntdll 是否存在，不会运行 Wine 或游戏。维护者可用 `bash scripts/test_wine32.sh` 加上相同三个路径，在临时 HOME 中测试构建、拒绝覆盖、回退和损坏检测。

用本分支构建的木漏日，在「编辑资料」选择 32 位 Windows 主程序，开启「32 位兼容」，保存后核对启动确认框。此路线不支持自定义前缀、替代目录或实测副本。不同书架共用运行程序，各自使用书架内的 `Wine/wow32` 前缀。原 `Wine/default` 的注册表、运行库及系统存档不会自动迁移。游戏目录仍然共用，切换前请备份存档。

## 回退

关闭作品的「32 位兼容」即可恢复普通 Wine 路线。若要停用整个副本，先关闭所有作品的该选项并退出相关进程，再执行 `/usr/bin/python3 scripts/wine32.py disable`。副本会改名为同目录的 `wow32.disabled`，已有同名文件时会停止。两个前缀均保留。要恢复，在目标空缺时把该目录改回 `wow32` 并执行 verify。

## 补丁范围

构建脚本内的 Wine 补丁在两个 32 → 64 位入口检测 CS 的 TI 位，必要时重试一次段切换。返回使用完整 iretq 路径，为 Unix 调用保存 EFLAGS。可能增加调用开销。此改动针对特定 Rosetta 行为，不能保证其他系统版本或具体游戏可用。Wine 源文件及修改按 [LGPL 2.1 或更新版本](../LICENSES/Wine.txt) 提供，仓库不含预编译 DLL。
