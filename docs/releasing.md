# 构建和发布

主分支为 `main`。稳定版本使用三段式版本号，发布候选版本使用 `X.Y.Z-rc.N`（N 为 1 至 9999），项目格式版本单独保存在 `schemaVersion`，目前为 `2.0.0`。仍支持读取 [旧格式](migration.md)。

## 从源码运行

安装 go.mod 要求的 Go 工具链和 Node.js 22，在项目根目录运行以下命令。

```sh
npm ci --prefix frontend
node scripts/build.mjs --local
```

本地构建会按当前平台重新检查网页资源、图标与版本，生成桌面程序、`bin/dzs`、技能、许可和独立 HTML 播放器。输出在 `build/local/<平台>-<架构>/<版本>/`，例如 `build/local/windows-amd64/0.5.0/`。调试构建不启用应用内安装。可在 `--local` 后追加 `windows arm64` 等目标。

构建会生成前端资源 `frontend/dist/` 和导出模板 `internal/exporter/player.html`。Go 编译时嵌入这些文件。另有可直接打开本地文稿的 `build/player/DeziroSlides.html`，详见[播放核心](player.md)。桌面端通过 Go 播放核心求值，使用 MyGo 绘制。修改共享引擎后须重新构建 WASM 和前端。调整第三方依赖后更新锁文件，执行 `go mod download` 和 `node scripts/notices.mjs`，复核许可证声明后重建前端。打包程序和单文件播放器均使用仓库中的 `LICENSE` 与 `THIRD_PARTY_NOTICES.txt`。

界面使用 [Deziro UI Native v0.10.5](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.10.5/packages/ui-native) 的五套原生主题，采用[上游双许可](https://github.com/qiyuanhuakai/deziro-ui/blob/v0.10.5/packages/ui-native/LICENSE)中的 MITNC-1.0。`themes.Read` 与 `themes.ReadSkin` 分别读取颜色配方和桌面控件定义，`desktop.CompileSkin`、`desktop.FromSkin` 负责应用。构建只依赖 `ui-native`。

| 设置 | 配置键 | 原生主题 |
| --- | --- | --- |
| 平白 | `flat` | `macos` |
| 液态玻璃 | `glass` | `liquid-glass` |
| 科幻 | `scifi` | `scifi` |
| 澄湾 | `cove` | `cove` |
| 折页 | `folio` | `folio` |

旧设置的云母迁移至平白，亚克力迁移至澄湾，保留深色模式。升级时运行 `go test -tags mygo_nowebview ./internal/ui ./internal/app ./internal/updates`，检查配方、明暗模式、窗口合成、菜单、未提交备注与更新通道。

## 构建安装包

在 Ubuntu 24.04 安装 `nsis` 和 `desktop-file-utils`。缩略图 DLL 使用 LLVM-MinGW 交叉编译，编辑器保持 `CGO_ENABLED=0`。按[发布工作流](../.github/workflows/release.yml)中 `Prepare Windows installer tools` 的下载地址和 SHA-256 固定工具链，把解压后的 `bin` 目录加入 `PATH`。完成前端构建后，在仓库根目录运行以下命令。

```sh
version=$(node -p 'require("./frontend/package.json").version')
for arch in amd64 arm64; do
  node scripts/build.mjs windows "$arch" "$version"
  node scripts/build.mjs linux "$arch" "$version"
  bash packaging/build.sh "$version" "$arch"
done
```

`build/` 存放构建中间文件。`dist/` 生成 Windows 当前用户安装程序和 Linux Debian 包。Windows 使用与更新器相同的应用标识注册卸载信息。Linux 启动器在首次运行时复制程序到用户数据目录，系统包升级时保留较新的应用内更新。只读环境会直接使用系统副本。开发实例关闭应用内安装。桌面安装版使用 `mygo_nowebview,mygo_noinspector,mygo_updates`，使更新后的首次启动接受 MyGo 的启动检查。CLI 使用 `mygo_nowebview,mygo_noinspector,dzscli`。只有带 `e2e` 构建标签的调试版可启用 MyGo 自动化接口。

## CI 与发布用时

日常 CI 目标为 5 分钟内，标签发布目标为 10 分钟内。以 GitHub Actions 从触发到结束的总时长计，包含排队和下载。任务超时只用来终止卡住的执行器，超时会让检查失败。

- **日常检查**　拉取请求和 `main` 推送并行运行 Windows、Linux 的单元测试与桌面集成测试，覆盖 Go 静态检查、前端、许可文件、原生编辑、演讲者窗口、录制、MCP 和无头导出。离线放映、计时和密集点线场景只在 Linux 的 Chromium 上做冒烟测试。
- **发布检查**　只复用本仓库 `main` 上同一提交已通过的推送 CI。未找到匹配结果时，发布流程会调用完整日常检查。Linux 全量竞态检测、Windows 字体与缩略图竞态检测、Chromium 全套测试的[两个分片](https://playwright.dev/docs/test-sharding)和四个平台的打包并行运行。浏览器每个分片先通过 `internal/testbook` 生成原生与网页端共同校验的两个 `.dzs` 文件，使用 `DZS_TEST_MIXED` 指定目录，覆盖两种播放器、交互授权、降级、导航取消及重启。每个平台验证本次构建的同一份安装包，签名时[汇集四组产物](https://github.com/actions/download-artifact)。
- **按需验证 Firefox**　大幅调整离线播放器、渲染方式、输入事件或窗口通信时，在 Actions 中打开 [Browser compatibility](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/browser.yml)，选择待测分支和 `firefox`，运行完整用例。也可以执行 `gh workflow run browser.yml --ref 分支名 -f engine=firefox`。这个流程只测试所选浏览器，不打包、不发布。Edge 保留为本地 Playwright 项目。
- **竞态检测**　Linux 用同一个表达式分别执行 `go test -race -run` 和 `go test -race -skip`，两组互补，新增测试也会自动进入其中一组。Windows 使用与安装包相同的 MyGo 构建副本，检查编辑器缩略图、演讲者窗口的后台预览和 DirectWrite 字体并发访问。
- **不发布的演练**　在 GitHub Actions 中对分支手动运行 Release。演练执行构建、测试、安装校验、公开样例导出和临时密钥更新测试。正式签名、发布与更新源写入只在标签上运行。

## 发布流程

1. 进入 `frontend` 目录，用 `npm version 0.5.0 --no-git-tag-version` 更新包版本和锁文件，示例版本请替换成目标版本。在 `docs/releases/v0.5.0.md` 写发布说明，并同步 `internal/dzs/types.go` 中的 `Writer` 和随附指南。MCP 创作能力读取同一个版本常量。构建时会核对网页播放器、文稿写入版本是否一致。打包时构建脚本统一注入应用版本、MyGo 版本和 Windows 资源版本。
2. 将[唯一升级基线](../packaging/baseline.json)换成上一正式版的版本号和四个安装包的 SHA-256，可从该版已验证的 `SHA256SUMS` 获取。每个平台只下载并校验自己对应的一个旧包。提交到 `main`，等待 [CI](../.github/workflows/ci.yml) 通过。
3. 将通过 CI 且带有 GitHub 签名的提交 ID 存入 `COMMIT_SHA`。执行 `git tag v0.5.0 "$COMMIT_SHA"` 和 `git push origin refs/tags/v0.5.0`。轻量标签指向已签名的提交。[发布工作流](../.github/workflows/release.yml) 检查版本、升级、文稿保留、关联、缩略图、迁移、导出、卸载和全新安装。[启动测试](../packaging/test-open.mjs)覆盖中文与特殊字符路径。[更新回退测试](../packaging/test-update-start.mjs)分别核对正常启动和启动中断后的版本、文件摘要与用户文稿。
4. 签名步骤读取仓库 Actions secret `SLIDES_UPDATE_KEY`。它是 Go Ed25519 私钥的 Base64 编码，须与 [内嵌公钥](../internal/updates/public.key.txt) 匹配。只在签名步骤提供私钥。不要将私钥、日志中的凭据或自定义镜像密钥提交到 Git。
5. 打包步骤附带四份公开 JSON、十九份 DZS 系列样稿、四份移除备注的演示 HTML，以及不含文稿的通用播放器 `DeziroSlides.html`。九个 `.dzsp` 组件包和签名目录 `packages.json` 单独发布。校验脚本检查固定文件列表、四对清单和更新包，并生成 `SHA256SUMS`。额外文件、空文件、缺件和符号链接都会阻止上传。
6. 将文件上传到草稿，下载后重新校验，并与本次构建的摘要清单逐字节比较。公开后再完整下载并复核。[发布脚本](../packaging/mirror.mjs)通过 GitHub 签名提交将四份清单写入 `updates` 分支。稳定版使用根目录，候选版使用 `preview/`。每次提交锁定父提交，完成后核对变动路径和文件内容。重跑会跳过旧版本和内容相同的版本，拒绝改写同版本的清单。运行 `node --test packaging/feed.test.mjs` 验证两条通道的发布规则。

候选版使用 `vX.Y.Z-rc.N` 标签，在 GitHub 标为 Pre-release，保留稳定版 Latest。Linux 包管理器用 `~rc.N` 表示候选版，Windows 在数字资源版本中用第四段区分候选版和正式版。rc.1 和 rc.2 的客户端只读稳定源，首次切换需手动安装 rc.3 或更新的候选版。

## 核对构建来源

v0.3.1 至 v0.3.6 重新序列化更新清单时会丢弃 `signature2`。这些版本需用安装包升级一次。此后每份新清单都必须包含原始元数据签名 `proof`、摘要签名 `signature` 和 MyGo 文件签名 `signature2`。最后一项绑定应用 ID、包类型、目标、版本和归档摘要，独立于兼容旧客户端的 `proof`。升级 MyGo 或修改应用 ID 时，核对 [签名实现](../internal/updates/feed.go) 与上游 `internal/update.File.Statement`。

普通测试用临时密钥构建隔离客户端并通过本地 HTTPS 服务运行 MyGo 的检查和安装。发布前另用已签名的真实归档运行同一测试。可在 Windows 或 Linux 的仓库根目录将 `SLIDES_VERIFY_RELEASE` 设为发布目录的绝对路径，运行 `go test -count=1 -tags mygo_nowebview -run TestNativeUpdateCycle -v ./internal/updates`。测试只在临时目录替换文件。

标签发布的独立签名任务在日常检查、竞态检测、浏览器回归和四套安装测试全部通过后运行。任务只读取已通过安装测试的两个 `-setup.exe` 和两个 `.deb`，通过 GitHub Actions 签发[构建来源证明](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations)。外部拉取请求不运行签名任务。核对时把文件名、完整提交 ID 和来源引用换成本次下载所属的值。

```sh
COMMIT_SHA=$(git rev-parse refs/tags/v0.5.0^{commit})
gh attestation verify DeziroSlides-0.5.0-windows-amd64-setup.exe \
  --repo qiyuanhuakai/deziroslides \
  --source-ref refs/tags/v0.5.0 \
  --source-digest "$COMMIT_SHA"
gh api "repos/qiyuanhuakai/deziroslides/commits/$COMMIT_SHA" --jq '.commit.verification | {verified,reason}'
```

提交页上的 Verified 标志对应提交签名。来源证明把安装包摘要与仓库和工作流关联。Windows 的 Authenticode 和应用内更新的 Ed25519 签名各有独立的验证流程。开发分支 CI 不触发稳定版更新清单，也不使用更新密钥。

## 核对下载

在仓库根目录用 [GitHub CLI](https://cli.github.com/) 下载发布资产到新的空目录。以下示例用于 Linux。验证程序应从可信的代码检出构建。脚本对固定列表重新计算摘要，逐个核对签名、文件长度、目标平台和下载地址。

```sh
gh release download v0.5.0 --dir .tmp/published-0.5.0
go build -o .tmp/package ./cmd/package
node packaging/release.mjs verify 0.5.0 .tmp/published-0.5.0 .tmp/package
```

Windows 可将两处 `.tmp/package` 改为 `.tmp/package.exe`。发布稳定版后，在隔离目录用旧版 `--check-feed` 确认发现新版。发布候选版后，用新版分别运行 `dzs --check-feed stable` 和 `dzs --check-feed preview`。核对 Latest 和四份稳定清单未变化，再逐字节比对 `preview/` 与候选版发布资产。用新版打开旧稿，第一份副本另存为 v2。

对已发布的包可以执行如下离线验证。将版本号和目标平台替换为实际值。

```sh
go run ./cmd/package verify .tmp/published-0.5.0/update-linux-amd64.json .tmp/published-0.5.0/DeziroSlides-0.5.0-linux-amd64.update
```

## 更新源

清单名为 `update-<os>-<arch>.json`。MyGo 通过自定义 `UpdateSource` 读取签名 HTTPS 清单，客户端不需要 GitHub API 或访问令牌。

- **稳定版**依次尝试自有 HTTPS 镜像 `DEZIROSLIDES_UPDATE_BASE`、[Latest 下载目录](https://github.com/qiyuanhuakai/deziroslides/releases/latest)、`https://raw.githubusercontent.com/qiyuanhuakai/deziroslides/updates/` 和 `https://cdn.jsdelivr.net/gh/qiyuanhuakai/deziroslides@updates/`。跳过任何误放的候选版。
- **预览版**同时检查稳定源，以及自有镜像、Raw 和 jsDelivr 的 `preview/` 子目录。先校验平台和签名，再按版本号选最新，顺序为 `rc.2 < rc.10 < 同版本正式版`。无法验证任何候选版时，仍可安装更高的正式版。
- 未保存选择时，候选版默认预览，正式版默认稳定。手动选择保存在 `settings.json` 的 `updateChannel`，可取 `stable` 或 `preview`。切换会取消检查并移除旧提示。安装期间锁定通道，切回稳定版不会降级。「启动时检查更新」与「后台安装，下次启动生效」分别控制检查和安装。
- `dzs --check-feed` 默认跟随应用通道。追加 `stable` 或 `preview` 仅对本次查询生效，不写设置、不安装。

自有镜像应保留签名清单原文，将对应的归档原样放在同一路径。下载程序先试镜像中的同名文件，请求失败后回到签名清单指定的正式下载地址。首次安装使用 Windows 的 `-setup.exe` 或 Linux 的 `.deb`。`.update` 使用 MyGo 兼容的 gzip 压缩 tar 数据流，包含桌面程序、`bin/dzs`（Windows 为 `bin/dzs.exe`）、`bin/resources` 中的技能及依赖、许可和第三方声明。独立 CLI 自带 MCP 服务和技能副本。安装程序和更新包共用 `packaging/skill-files.txt`，测试会与 Go 内嵌的资源逐项核对。MyGo 按顶层目录替换和恢复 `bin`，请将个人文件和自行修改的技能保存在安装目录外。更新不会替换卸载器、系统启动器或修改 PATH。Linux 的旧版系统级 CLI 需要由新 Debian 包一次性迁移到共享启动器。应用先检查平台及元数据签名，再由 MyGo 校验版本、大小和归档签名。设置中可关闭启动检查。安装失败不会请求重启，安装期间发生编辑或正在放映时，新版本等下次启动生效。
