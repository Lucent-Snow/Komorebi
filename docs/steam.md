# 本机 Steam 联动（实验性）

## 识别和启动

1. 用「添加游戏」选择本机 Windows 版安装库下的 `steamapps/common/<作品目录>`。单个作品只有目录名时，会尝试用同库唯一匹配的安装清单补全标题。查看清单无需启动 Steam 或安装桥接组件。也可在仓库根执行 `go run ./cmd/steamlist "/绝对路径/库根目录"`。输出包含路径和作品编号，请留在本机。
2. 按下文准备组件，打开官方 Mac Steam 并登录拥有本作的账号。在「编辑资料」选择安装目录根部的 Windows 主程序，核对清单编号，开启「本机 Steam」并保存。默认关闭。自定义前缀、替代入口及实测副本不使用此路线。
3. 点击「开始游戏」并核对程序和编号。**仅检查连接也会加载游戏随附的 Steamworks DLL**，只检查可信安装。检查会使用客户端会话，可能产生联网活动。确认启动会重新检查客户端签名、登录、应用编号和订阅状态，失败时停止。不会自动切换到普通 Wine。
4. 关闭作品的开关即可退回原路线。每个书架使用自己的 `Wine/steam-<AppID>` 前缀，不迁移其他前缀的存档。独立前缀不能隔离文件访问。游戏仍能改写安装目录，Steam 也可能同步云存档。切换前请备份进度。

清单仅用于匹配安装位置。主程序和同目录的 steam_api.dll 或 steam_api64.dll 必须匹配位数。含独立 steam_appid.txt、链接或冲突清单的安装可能被拒绝。检查通过仍可能在后续接口、视频或渲染阶段失败。尚未系统验证覆盖层、成就、云存档冲突和多种客户端版本。

## 构建前提

常规构建不下载或安装这些组件。先按 [Wine 兼容环境](wine32.md) 准备独立的 wow32 副本。以下操作从仓库根目录开始，使用同一个 Bash 会话。仅使用可信输入，遵守各上游项目的许可。运行组件需要 Rosetta 和包含 x86_64 客户端库的官方 Mac Steam。

## 离线重建 Wine 11 的 lsteamclient

本包只提供本机重建脚本、构建时的条件调整和预期摘要。输出为两种位宽的 Windows DLL 和一个共用的 x86_64 Mach-O 模块。执行重建不会启动 Wine、Steam 或游戏，也不会安装组件。构建用的 `winebuild` 是从 Wine 源码单独编译的工具。

## 准备输入

本机基准环境为 Apple Silicon、macOS 15.7.3、Command Line Tools、Apple Clang 17.0.0（clang-1700.0.13.5）、ld 1167.5 和 macOS 15.5 SDK。脚本设置 `MACOSX_DEPLOYMENT_TARGET=15.0`。工具链位置固定为 `/Library/Developer/CommandLineTools`，隔离运行依赖系统的 `sandbox-exec`。

按下面顺序提供五个本地文件。脚本会在展开归档前核对 `steam-build.sh` 中固定的 SHA-256。末两项请从可信的 Wine 11 构建取得，可用 `/usr/bin/shasum -a 256` 与下表核对。

| 参数 | 版本或来源 |
| --- | --- |
| `PROTIUM_TGZ` | [Protium 的 macos-port 源码归档](https://codeload.github.com/0xLeathery/protium/tar.gz/d6d00f58aebb5c980244a966925fe5a20f33a8e7)，固定提交 [d6d00f58](https://github.com/0xLeathery/protium/tree/d6d00f58aebb5c980244a966925fe5a20f33a8e7/lsteamclient) |
| `WINE_TGZ` | [Wine 11.0 标签归档](https://codeload.github.com/wine-mirror/wine/tar.gz/refs/tags/wine-11.0)，对应 [db11d0fe](https://github.com/wine-mirror/wine/tree/db11d0fe6a169c457e23d007e20404643d067aa8) |
| `LLVM_TXZ` | [LLVM-MinGW 20261215](https://github.com/mstorsjo/llvm-mingw/releases/tag/20261215) 的 `llvm-mingw-20261215-ucrt-macos-universal.tar.xz` |
| `CONFIG_H` | Wine 11.0 为 macOS x86_64 生成的 `include/config.h`，基准摘要 `342b6a96c60b195cc1bb29d2c4ed50b77b4a9a8edc357e3268f7d0cfd2fb1d47` |
| `NTDLL_SO` | x86_64 Mach-O 的 `ntdll.so`，原始安装名为 `ntdll.so`，基准摘要 `dfb9d4d4d6e7fd3dc537c1bacd69cb3a6bb46ae98311bb5358df3c4eab470c3f` |

## 重建和验收

为脚本目录和五个输入设置绝对路径。使用一处全新的私有目录，在该目录外保留脚本和输入。以下示例用环境变量传递路径。

```bash
KIT="$PWD/scripts"
umask 077
work=$(/usr/bin/mktemp -d "${TMPDIR%/}/lsteam-rebuild.XXXXXXXX") || exit 1
(cd "$work" &&
/bin/bash "$KIT/steam-build.sh" "$PROTIUM_TGZ" "$WINE_TGZ" "$LLVM_TXZ" "$CONFIG_H" "$NTDLL_SO")
```

复制本地输入后，脚本用 `isolated` 清理环境、降低调度优先级、禁止网络、限制写入区域，在隔离环境中解压、打补丁、依次编译和链接。入口不会联网下载输入。编译详情保留在工作目录的 `tmp/build.log` 和各架构日志内。

- `dist/i386-windows/lsteamclient.dll` 和 `dist/x86_64-windows/lsteamclient.dll` 使用上游 spec 生成导出，两者各应有 74 个导出项。上游包含占位实现，导出数不能反映功能覆盖率。
- `dist/x86_64-unix/lsteamclient.so` 应为未签名的 x86_64 动态库，保留链接器生成的 `LC_UUID`。去掉 UUID 会导致本机 dyld 拒绝加载。库引用 `@loader_path/ntdll.so`，运行时需要同目录的配套 ntdll。
- `check_layout.py` 检查原生和 WoW64 调用表的顺序，分别比较两组 Windows 与 Unix 端对应参数结构体的总大小。该检查不涵盖所有字段偏移或运行时行为。
- 末尾按 `artifacts.sha256` 比对三个生成物。成功时三行均为 `OK`。更换工具链、输入、补丁或给产物签名都可能改变摘要。若失败，请保留日志，在新目录重新核验。

## 修改范围

以[上游 macOS 构建脚本](https://github.com/0xLeathery/protium/blob/d6d00f58aebb5c980244a966925fe5a20f33a8e7/macos/build-steam-bridge.sh)和原始 Makefile 为参照。`steam-build.sh` 将两个源文件中的四处 Apple ARM64 条件扩展到 Apple x86_64，沿用上游 Mac 虚拟键映射，并允许原生客户端缺少 `Steam_IsKnownInterface` 和 `Steam_NotifyMissingInterface` 这两个接口报告函数。接口创建和回调依旧依赖原生客户端的五个必需导出。补丁不更改账号、授权或订阅判断。

运行时的 Wine 加载路径和原生 Steam 客户端通信另行验证。构建成功仅说明给定输入能生成匹配的组件，不能据此判断任意游戏、覆盖层或授权流程可用。本包不含上游源码归档、工具链、Wine、Steam 客户端或编译产物，不授予再分发权。

## 安装到独立目录

桥接重建成功后，在仓库根执行以下命令。准备脚本会复核三个桥接文件的摘要，给本地 Mach-O 签名，并关联同级 wow32 中的 ntdll。已有目标会被拒绝。

```bash
export LLVM_MINGW_BIN="$work/llvm/bin"
bash scripts/steamcheck.sh &&
bash scripts/steam-install.sh "$HOME/Library/Application Support/Komorebi/Runtimes/steam" "$work"
```

停用时先在作品资料里关闭开关，退出游戏和木漏日，再移走 Runtimes 下的 steam 目录。保留书架中各作品前缀和原安装目录，避免丢失存档。
