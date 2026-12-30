<p align="center"><img src="assets/mark.svg" width="72" alt="木漏日"></p>

<h1 align="center">木漏日 · Komorebi</h1>
<p align="center">在 Apple Silicon Mac 上整理本地 Galgame，验证每个版本究竟能玩到哪一步。</p>
<p align="center"><a href="docs/playtest.md">实测指南</a> · <a href="docs/agent-prompt.md">复制给 Agent 的提示词</a> · <a href="CONTRIBUTING.md">提交 PR</a> · <a href="docs/architecture.md">内核与架构</a></p>

木漏日是一个开发中的 macOS 启动器。把已经解压的游戏目录拖到书架，选择启动方式，记录进度，按需备份存档。作品库保存在本机。首次启动是空书架，仓库里没有游戏、补丁、商业封面、存档或 Wine 发行包。

**兼容性以实测范围为准。** PF8 文件头是线索，内核探测可以确认资源格式，只有实际游玩才能确认正文、声音和存读档。每种发行版、补丁和启动路线分开记录。公开报告见 [compat/reports](compat/reports)，运行 `./build/compat matrix` 查看汇总。空目录表示还没有经合并的实测报告。

**本机 Steam（实验性）**　单独导入 Windows 版 Steam 游戏目录时，木漏日会尝试从本地清单补全标题。连接 Mac 客户端需要另装组件，并在「编辑资料」按作品开启，默认关闭。请先阅读[本机 Steam 配置与限制](docs/steam.md)和 [Wine 兼容环境](docs/wine32.md)。

## 第一次运行

需要 Git、make、Go 1.27.3 或支持自动选择此工具链的 Go。构建应用还需要 Apple Silicon、macOS 14 以上、Xcode Command Line Tools 和 Python 3。第一次构建可能需要联网取 Go 工具链、锁定的依赖和指定的内核包。

```sh
git clone https://github.com/Lucent-Snow/Komorebi.git
cd Komorebi
make demo
```

演示只生成临时文件头。你会看到 `artemis-pf8` 和 `kirikiri-xp3` 两个候选，状态均为「未运行」。安装器被跳过。这个步骤无需游戏、内核或 GitHub 账号。

### 想帮忙测兼容性

```sh
make smoke
./build/compat scan -probe "$GAME_ROOT"
./build/compat prepare -fresh "$GAME"
```

先将 `GAME_ROOT` 设为获准扫描的游戏集合目录，`GAME` 设为其中一部已解压游戏的根目录。`prepare -fresh` 在同一 APFS 卷建立独立副本，留空常见存档目录，并输出下一条 `play` 命令。请先核对作品实际保存位置，系统目录和其他位置的存档可能仍可访问。`play` 打开测试书架，由你选择路线并手动启动。请用新存档位，退出游戏后按[实测指南](docs/playtest.md)生成报告。

**隐私提醒**　公开编号可以反查作品。只有你明确愿意公开的条目才应进入 PR。工具默认只预览，绝不自动上传。请勿分享原始终端输出或目录清单。

### 只想在本机使用启动器

```sh
make app
open build/Komorebi.app
```

日常模式会直接关联你的游戏目录。它与实测副本使用不同的书架。原生路线通过 ShinkiEMU CoreKit ABI 4 接入固定版本的 ARTEMIS 内核，针对部分 PF8 游戏。Windows 主程序可以选择本机另装的 Wine，已有的 Mac 应用交给系统打开。识别到 XP3、Unity、Ren’Py 等线索不代表已经接入对应原生内核。依赖特定 Windows 程序的汉化可能只在 Wine 下有效。

构建产物使用本机临时签名，尚无 Developer ID 签名或公证。只在信任源码、内核和所选游戏时运行。独立副本用于隔离文件变更，游戏进程仍拥有当前用户权限。

## 参与项目

- 初次接手请看 [AGENTS.md](AGENTS.md)。开发、构建与恢复步骤见[维护说明](docs/development.md)。
- 兼容性提交按[报告契约](docs/reports.md)生成，按[贡献指南](CONTRIBUTING.md)检查。代码改动单独提 PR。
- 仓库公开供审阅和协作。原创部分暂未授予额外开源许可，见 [LICENSE](LICENSE)。第三方权利与来源见 [LICENSES/NOTICE.txt](LICENSES/NOTICE.txt)。
