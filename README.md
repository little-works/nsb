# Not Sing-Box

Go + MyGo native 的 sing-box 桌面管理器，当前聚焦 Windows 复刻。项目按 `gui / core / server` 分层，桌面直接调用共享业务层，通过 HTTP 客户端访问 sing-box 的 Clash API。

## 开发

开发环境需要 Go 1.27.3 或更高版本。

```sh
go tool mygo dev .
go test ./...
go tool mygo vet .
```

`mise run dev` 执行 `go tool mygo dev .`，代码变化后自动重编译并重启应用。开发模式通过 `mygo.IsDev()` 判断，使用 `gui/dev-config` 和 `gui/dev-data`；生产构建读取 `~/.config/nsb`（`profiles/`、`snippets/`）和 `~/.nsb`。可通过 `--dev` 覆盖开发模式，或通过 `--config-dir`、`--data-dir` 指定隔离目录。

应用包含代理、方案、片段、日志、连接、设置六个页面，支持内核下载与本地导入、测速、托盘、自启动、系统代理和定时更新。GitHub 请求自动附带 `GITHUB_TOKEN` 环境变量以提升接口配额。关闭窗口隐藏到托盘，通过托盘退出。JSON 配置使用左侧键导航、右侧内容的视图，选中节点可直接编辑，写回时格式化整份文档；JavaScript 钩子使用 MyGo 原生代码编辑器。系统代理配置支持 Windows。

## 代码结构

- `core`：独立的共享业务层，负责片段模型、订阅解析、引用重写、片段组合、JavaScript 钩子、下载、调度、存储和数据归档。
- `gui/app`：原生页面、表单状态、交互协调与后台结果发布。
- `gui/desktop`：内核进程、Clash API、系统代理、内核安装和桌面业务协调。
- `gui/cmd/nsb`：桌面入口。
- `server`：独立 HTTP 服务和入口，面向云端组合订阅计算，目前提供健康检查骨架。

## 数据与配置

数据导入导出使用 portable data v2 格式，可在设置页面操作。配置按条目存放在 `profiles/<id>.json` 和 `snippets/<id>.json`；`app-config.json` 只保存端口、语言、主题。系统代理开关、当前方案和更新时间写入 `~/.nsb/app-runtime.json`。内容未变化的文件跳过写入。文件通过原子替换写入；读取损坏配置时显示错误并保留原文件。

导入按名称覆盖匹配条目并保留已有 ID；无效条目跳过并显示报告。订阅格式按内容自动识别：依次尝试 sing-box JSONC、Clash YAML、分享链接列表（vless / hysteria2 / anytls / tuic）。Clash 订阅只提取并转换 `proxies`，其余字段由片段钩子处理。片段分为本地与远程两类，方案按片段顺序组合，规则按顺序优先匹配。远程片段可单独刷新，列表中显示最近更新时间与上次解析错误。

钩子使用同步 JavaScript：片段带唯一的 `key`，片段导出 `onSnippet({snippet, singbox, remote, clash})`，方案导出 `onGenerate({singbox, snippets})`，其中 `snippets` 以片段 `key` 为键，值为片段的名称、来源和 `singbox` 内容；内核启动前导出 `onFinalize({singbox})`。由 moejs 执行，单次最多 5 秒、64 MiB，`log()` 输出到日志页，可随操作取消。片段和方案各有独立的钩子调试页，打开时按当前输入运行一次，可手动重跑，并切换查看输出、输入和 `log()` 记录；方案钩子调试页可切换调试 `onGenerate` 或 `onFinalize`。Cron 支持秒级六/七字段格式、Sunday=1、可选年份，以及日与星期同时匹配的语义。

## 构建

Windows 程序和 setup 安装程序由 MyGo 一次构建产出：

```powershell
go tool mygo build -platform windows/amd64 .
```

产物位于 `dist/windows-amd64/`，包括 `NSB.exe` 和 `nsb-setup-<version>-amd64.exe`。MyGo 自动准备打包工具。版本、图标和程序标识统一在 `mygo.json` 配置。

当前以 Windows 为验收目标，优先完善主要功能与页面体验。

## HTTP server

```sh
go run ./server/cmd/nsb-server --listen :8080
curl http://127.0.0.1:8080/healthz
# 云端独立构建示例
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/nsb-server ./server/cmd/nsb-server
```

server 作为独立进程运行，当前提供健康检查、超时和优雅退出。

## 开发检查

```sh
go test ./...
go tool mygo vet .
```

核心覆盖解析、组合顺序、去重、命名空间与钩子边界，原生页面包含跨帧交互检查。验证范围与改动匹配，优先保障 Windows 主要功能和页面体验。
