# 向木漏日提交 PR

实测报告和代码修复请用不同分支、不同 PR。报告只新增文件。不要提交原始游戏、游戏哈希、截图、音视频、存档、日志、路径、终端原文、个人信息或本地测试编号。GitHub 会公开账号、提交身份、提交时间和作品编号。未获得机主许可的结果只在本机保留。

## 1 · 在独立工作区准备

以下命令假设用 [README](README.md) 的地址完整克隆，`origin` 指向 `Lucent-Snow/Komorebi`。若先 fork 再克隆，请把下面用于读取的 `origin/main` 换成实际的上游远端分支。不要重置或清除不属于本次任务的变更。

```sh
git status --short --branch
git fetch origin main
git switch -c compat/mac-playtest origin/main
make demo
make check
make smoke
```

已有同名分支时使用新的中性分支名，避免在名称里写游戏、设备或个人信息。`make smoke` 会把当前源码修订号写入工具和应用，实测过程中不要切换版本。按[实测指南](docs/playtest.md)测试，按[报告契约](docs/reports.md)先看预览，获准后才加 `-write`。

## 2 · 审核将要提交的内容

```sh
./build/compat check
./build/compat matrix
git status --short --untracked-files=all
# REPORT_FILE 是 -write 输出的单个相对路径。每个文件分别确认和暂存
git add -- "$REPORT_FILE"
git diff --cached --check
git diff --cached
./build/compat review --staged
python3 scripts/public_tree.py --staged
```

只暂存自己逐个核对过的 JSON。不要批量暂存。`review --staged` 读取 Git 暂存区中的实际文件内容。`public_tree.py` 检查整个暂存树的文件类型、大小和部分敏感模式，不能替代人工复核。检查失败时先修正来源，避免手改报告。

提交前在本机检查 Git 作者身份是否适合公开，建议使用 GitHub 提供的 noreply 地址。未经允许不要改全局 Git 配置。下面示例只对这一次提交指定公开账号及该账号的 noreply 地址，需要已登录 GitHub CLI。

```sh
LOGIN=$(gh api user --jq .login)
USER_ID=$(gh api user --jq .id)
git -c user.name="$LOGIN" -c user.email="$USER_ID+$LOGIN@users.noreply.github.com" \
  commit -m "compat: add Apple Silicon playtest reports"
git fetch origin main
git log --format=fuller origin/main..HEAD
git diff --stat origin/main...HEAD
./build/compat review --base origin/main
```

最后一步逐个检查新增提交。以前提交过私密内容再删除，旧提交仍然可读。此时不要推送该分支。可从干净的上游另建分支，只带入通过审核的报告。**首个 push 就会公开历史，CI 不能撤回已经公开的内容。**

## 3 · 获得同意后从自己的 fork 发 PR

让机主确认条目、公开身份、分支差异和 PR 文案。获得明确授权后再继续。没有 GitHub CLI 时，可以在 GitHub 上 fork，按同样的远端关系推送，再创建 Pull Request。没有凭据或未获授权就停在本地。

```sh
# 如已有 fork 或同名远端，先确认归属，跳过相应的创建命令
gh repo fork Lucent-Snow/Komorebi --clone=false --remote=false
git remote add fork "https://github.com/$LOGIN/Komorebi.git"
BRANCH=$(git branch --show-current)
git push -u fork "HEAD:refs/heads/$BRANCH"
gh pr create --repo Lucent-Snow/Komorebi --base main --head "$LOGIN:$BRANCH" \
  --title "compat: Apple Silicon 实测报告" \
  --body-file .local/pr-body.md
```

先根据 [PR 模板](.github/PULL_REQUEST_TEMPLATE.md)在本机准备 `.local/pr-body.md`，只写验证范围、失败分类、未测项目和检查结果。禁止上传附件。查看 CI 结果，保留失败证据，不要为了得到通过标记修改观察结论。

## 代码 PR

改引擎识别优先加虚构目录回归测试。改报告格式要考虑历史文件兼容和恶意输入。改 UI 用 `make preview` 检视小窗、深色、Retina 和空书架。运行 `make check`、`make smoke` 和 `go test -race ./...`，说明实际设备限制。不要把本机游戏作为 CI 依赖，也不要把真实游戏内容放进测试数据。第三方材料须保留原始授权与声明。
