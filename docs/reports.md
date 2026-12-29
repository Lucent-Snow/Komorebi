# 兼容性报告 v1

字段、校验和编码以 [internal/compat/report.go](../internal/compat/report.go) 为准，输出目录与文件规则见 [store.go](../internal/compat/store.go)。报告是一位实测者对一个版本、一次配置、一条路线的观察。即使本轮全部通过，也不能推断整部作品可通关。

## 生成与预览

先按[实测指南](playtest.md)取得本地 `CASE_ID`，设定 `GAME` 为单部游戏的根目录。`WORK_ID` 使用机主确认可以公开的 VNDB `v` 号、Steam `steam-` AppID 或 Bangumi `bgm-` subject ID，例如前缀后接不带前导零的数字。不能确认编号时保留本地记录。

下方是**互相独立的命令示例**，所有参数必须换成本次实际观察。标志放在编号或目录之前。默认将完整 JSON 输出到本机，加入 `-write` 才会创建文件。

```sh
# 只报告资源探测。非 PF8 或只做静态扫描时去掉 -probe
./build/compat report -route scan -probe -id "$WORK_ID" \
  -edition retail -lang ja -patch none "$GAME"

# 假设已进入剧情，确认文字、声音、操作和退出，其余未测
./build/compat report -route native -id "$WORK_ID" \
  -edition retail -lang ja -patch none \
  -pass title,story,text,audio,input,quit "$CASE_ID"

# 假设已尝试原生启动但程序在标题前崩溃
./build/compat report -route native -id "$WORK_ID" \
  -edition retail -lang ja -patch none -fail title -issue crash "$CASE_ID"

# 假设用 Wine 验证了汉化，存档后未能读回
./build/compat report -route wine -wine-version 10.0 -id "$WORK_ID" \
  -edition download -lang zh-Hans -patch exe \
  -pass title,story,text,save,quit -fail reload -issue reload "$CASE_ID"
```

核对无误后重跑**同一条**命令，在最后一个位置参数之前插入 `-write`。标准输出只给出相对路径。不要手写或手改 JSON。协议不会上传数据，也不读取作品主程序的内容哈希。

## 字段语义

| 字段 | 记录方式 |
| --- | --- |
| `schema`、`revision` | 当前规范版本和构建所用的完整 Git 提交号。报告 PR 检查该提交是否在目标分支历史内 |
| `id` | 只允许 `v`、`steam-`、`bgm-` 后接 1 至 10 位正整数。编号可以反查作品，提交前需人工确认对应关系 |
| `edition` | `steam`、`retail`、`download`、`trial`、`other`，分别对应 Steam、实体、其他下载、体验版和其他已确认版本 |
| `lang` 参数 → `language` | `ja`、`zh-Hans`、`zh-Hant`、`en`、`other`。填本次要验证的版本语言。实际出现的语言不符时记录 `text` 失败和 `translation` 问题 |
| `patch` | `none`、`official`、`resources`、`exe`、`mixed`、`other`，对应无补丁、官方、资源、Windows 程序、混合和其他已确认类型 |
| `macos`、`arch` | 自动记录主次版本和 `arm64`。不记录机型、设备标识、账户或时间 |
| `engine` | 文件线索。`windows-unknown` 表示有候选主程序但线索不足，`undetected` 表示该根目录没有候选 |
| `probe`、`core` | `not-run` 表示没有探测。`recognized` 是内核接受资源，`rejected` 是明确返回格式不匹配，`error` 和 `timeout` 单独表示异常和超时。探测过才带内核版本 |
| `route`、`evidence` | `scan` 只能对应扫描。`native` 或 `wine` 读取独立资料库内对应路线的实测记录。`attempt` 是进程未成功创建，只能记录标题前失败。`session` 表示进程已创建并结束，包括随后崩溃的情况 |
| `scale`、`wine` | 原生倍率从启动时配置读取。Wine 路线另填已核实的数字版本，接受两段或三段。不要填程序路径 |
| `checks` | [十项验收](playtest.md)逐一记为 `pass`、`fail` 或 `untested`。`-pass` 和 `-fail` 用英文逗号分隔，未列出的项自动留空为 `untested` |
| `issue` | 失败时选择一个最主要问题分类，无失败时省略。运行 `./build/compat help` 查看全部允许值 |

扫描禁止填写任何通过或失败项。实机至少要判断标题。除退出外，后续阶段需要标题通过。正文、输入、声音、存档需要实际进入剧情。读档需要先成功保存。遇到无法按规则表述的情况，保留未测并向维护者说明协议缺口，避免强行填入不实结论。

## 文件与校验

工具按 `compat/reports/<id>/<route>-<16位摘要>.json` 生成文件。摘要只取自公开 JSON 的 SHA-256 前 8 字节，用于去重和避免覆盖。相同输入不会覆盖已有报告。与之前结果不同的复测作为新文件提交。

```sh
./build/compat check
./build/compat matrix
```

检查会拒绝超过 4 KiB、未知或重复字段、额外尾部、错误文件名、可执行文件、链接和不成立的阶段组合。错误返回非零退出码。矩阵按报告逐行展示，不把不同语言、发行版、补丁和路线拼成一个“兼容率”。工具能检查结构和部分前置条件，无法替代人工判断游戏表现、ID 是否匹配或声明是否真实。
