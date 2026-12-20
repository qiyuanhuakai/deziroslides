# 构建和发布

主分支为 `main`。程序版本遵守稳定版三段式版本号，项目格式版本单独保存在 `schemaVersion`，目前为 `1.0.0`。

## 从源码运行

安装 go.mod 要求的 Go 工具链和 Node.js 22，在项目根目录运行以下命令。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go build -trimpath -o build/dev .
go run .
```

前端构建生成 `frontend/dist/` 和 `internal/exporter/player.html`，Go 编译时嵌入。修改 Go 绑定后执行 `go run -trimpath . --bindings`，提交生成的 `frontend/generated.ts`，并再次构建前端。调整第三方依赖后更新锁文件，执行 `go mod download` 和 `node scripts/notices.mjs`，复核许可证声明后重建前端。打包程序和单文件播放器均使用仓库中的 `LICENSE` 与 `THIRD_PARTY_NOTICES.txt`。

外观由 `ui-native` v0.8.0 的 `themes` 包直接提供。设置中的 `flat` 对应 `macos`（FlatWhite），`glass` 对应 `liquid-glass`。两个配置均采用 MIT 许可。升级时运行 `go test ./internal/ui` 检查浅色和深色主题、窗口模糊参数、弹窗状态与未提交备注。

运行 `node scripts/build.mjs windows amd64` 或 `node scripts/build.mjs linux arm64` 构建嵌入版本和更新公钥的便携程序。普通 `go run .` 开发实例关闭应用内安装，以保护工作区。只有带 `e2e` 构建标签的调试版可启用 MyGo 自动化接口。

## 发布流程

1. 进入 `frontend` 目录，用 `npm version 0.0.2 --no-git-tag-version` 更新包版本和锁文件，示例版本请替换成目标版本。在 `docs/releases/v0.0.2.md` 写发布说明。打包时构建脚本统一注入应用版本、MyGo 版本和 Windows 资源版本。
2. 提交并推送到 `main`，检查 Windows 和 Ubuntu 的 [CI](../.github/workflows/ci.yml)。CI 包含 Go 静态检查、测试、Linux 竞争检测、生成绑定差异、原生编辑器、双窗口放映、MCP 和 Playwright 测试。
3. 在已验证的提交上执行 `git tag -a v0.0.2 -m "DeziroSlides v0.0.2"` 和 `git push origin v0.0.2`。[发布工作流](../.github/workflows/release.yml) 再次运行检查，校验标签和包版本，编译 Windows 与 Linux 的 amd64、arm64 版本。
4. 签名步骤读取仓库 Actions secret `SLIDES_UPDATE_KEY`。它是 Go Ed25519 私钥的 Base64 编码，须与 [内嵌公钥](../internal/updates/public.key.txt) 匹配。只在签名步骤提供私钥。不要将私钥、日志中的凭据或自定义镜像密钥提交到 Git。
5. 工作流校验每个签名和下载地址，将文件、示例和 SHA256SUMS 上传到草稿后公开发布，并从已发布版本重新下载平台清单，推送到独立的 `updates` 分支。已公开版本不会被重新上传覆盖。

对已发布的包可以执行如下离线验证。将版本号和目标平台替换为实际值。

```sh
go run ./cmd/package verify dist/update-linux-amd64.json dist/DeziroSlides-0.0.1-linux-amd64.tar.gz
```

## 更新源

清单名为 `update-<os>-<arch>.json`。前端不需要 API token。启动检查通过自定义 MyGo UpdateSource 读取 HTTPS 清单。

1. 若设置了 `DEZIROSLIDES_UPDATE_BASE`，先请求该地址。
2. 然后请求 `https://github.com/qiyuanhuakai/deziroslides/releases/latest/download/`。
3. 失败时尝试 `https://raw.githubusercontent.com/qiyuanhuakai/deziroslides/updates/` 和 `https://cdn.jsdelivr.net/gh/qiyuanhuakai/deziroslides@updates/`。

自有镜像应保留签名清单原文，将对应的归档原样放在同一路径。下载程序先试镜像中的同名文件，请求失败后回到签名清单指定的正式下载地址。更新包为 tar.gz，Windows 首次安装另提供 ZIP。应用先检查平台及元数据签名，再由 MyGo 校验版本、大小和归档签名。设置中可关闭启动检查。安装失败不会请求重启，安装期间发生编辑或正在放映时，新版本等下次启动生效。
