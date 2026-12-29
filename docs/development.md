# 构建、日常使用与维护

## 工具与依赖

从仓库根目录执行。目标是 macOS 14 以上的 Apple Silicon，Go 版号在 [go.mod](../go.mod)，依赖校验在 [go.sum](../go.sum)。需要 Git、make、Xcode Command Line Tools、Python 3 和 macOS 系统工具。`xcode-select -p`、`uname -m` 与 `go version` 可检查环境。首次使用需联网取得工具链和 Go 模块。自检、扫描和本地运行不需要账户、数据库、密钥或云盘。

```sh
make demo
make test
make check
make smoke
go test -race ./...
```

`make test` 运行无需 GUI 的测试，包含临时 Git 仓库、目录识别、会话和错误输入。`make check` 加上报告树、格式、依赖、静态分析、MyGo 交互和播放器编译。`make smoke` 构建完整应用、校验内核和签名，用虚构文件验证探测失败与副本隔离。`make preview` 仅用虚构别名生成 `build/previews/` 下的浅色、深色、列表和不同分辨率截图，需人工查看。普通 `go test` 不启动真实游戏。

[构建脚本](../scripts/build.sh) 在 `build/` 里暂存新应用，通过校验后替换同标识的旧构建，不安装到系统。`make app` 会在本地缺失时运行 [fetch-core.sh](../scripts/fetch-core.sh)，只取指定的上游压缩包并校验 ZIP 和动态库摘要。已有同一版本的完整解压包时，可以设置 `CORE_DIR` 指向包含动态库、`core.json` 和 `licenses/` 的目录。无需其他环境变量。

### 日常书架

```sh
open build/Komorebi.app
# 或用一份独立的空开发书架
open -n build/Komorebi.app --args -profile "$PWD/build/dev-library"
```

首次启动可拖入已解压的目录或主程序。详情里可以切换启动方式、修正主程序、指定原生归档、修改封面、标题和笔记。目录中的 `cover`、`poster`、`封面` 等图片可作为封面，`hero`、`banner`、`横幅` 等可作主图。支持 JPEG、PNG 和 WebP。自选图片按路径引用。封面建议 2∶3，横图主体靠右。没有封面时使用内置矢量图和作品名。

可选别名表放在[书架目录](architecture.md)的 `titles.local.json`，默认不存在。使用唯一数字 ID 和非空标题。下面是虚构示例。

```json
[
  {"ID":"101","Title":"海边来信","Alt":"Ocean Letter","Brand":"Paper Studio","Year":"2026","Keys":["ocean"]}
]
```

日常书架和实测副本分离。游戏内按键定义依作品而异。原生路线通常在游戏目录下使用 `savedata`，Wine 路线可能使用前缀内的应用数据或游戏目录里的保存文件。请分别检查。找不到常见目录不表示没有存档。ZIP 备份只收录常规文件，跳过符号链接，限制 512 MiB 和 10,000 个文件。仅移除书架项不会删除游戏和存档。

## 故障排查与恢复

| 现象 | 做法 |
| --- | --- |
| 缺内核、下载中断或摘要不符 | 检查网络与发布包来源，保留上次正常的应用，重新运行 `bash scripts/fetch-core.sh` 和 `make app`。不要跳过摘要或签名校验 |
| 签名、架构或播放器错误 | 检查 `uname -m` 和命令行工具。用 `codesign --verify --deep --strict build/Komorebi.app`、`build/Komorebi.app/Contents/MacOS/Komorebi -verify` 复核 |
| `local` 构建不能提交报告 | 查看 `git status --short`，从未修改的上游主分支另建工作区，重新构建、建立新副本并复测。不要篡改历史版本字段 |
| 游戏无法识别 | 选择更深层的单部根目录。确认是已解压、可读、真实下载的文件。只有安装器时不要为了测试执行它 |
| 探测通过但正文打不开 | 属于实测问题。记录失败阶段和分类，确认是否依赖 Windows 程序或不同补丁。切换路线后重新实测 |
| 库文件损坏或书架为空 | 关闭应用，确认 `-profile` 对应的实际路径，先保留原文件，再从可信副本恢复 `library.json`。不要把一个资料库同时交给多个写入者 |
| 恢复游戏进度 | 关闭游戏，先保留现有目录，再人工核实备份的作品、版本和路线，解到相应存档位置。当前没有自动恢复或跨路线合并 |

### 升级规定的内核

从 [第三方声明](../LICENSES/NOTICE.txt) 核对源码、ABI、许可证和发布物。升级时同步更新下载地址、ZIP 与动态库摘要、[探测器](../internal/artemis/probe.go)版本常量、构建检查和来源声明。保留对旧报告的读取能力，必要时引入新的 schema。用 `make smoke` 和已授权副本分别验证识别、拒绝、启动、退出、保存、重开与读档。失败时在独立工作区检出上个正常提交并用原固定依赖重建，保留旧书架和测试副本。
