# GitHub 访问助手

一个 Windows 单文件小工具：为本机挑选**当前最快可用的 GitHub IP**，写入系统 hosts，让 GitHub 页面、头像、raw 文件、Releases 下载直接连通。不需要代理、不需要装证书、不需要额外客户端。

![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8) ![Platform](https://img.shields.io/badge/platform-Windows%20x64-0078D4) ![License](https://img.shields.io/badge/license-MIT-green)

## 特性

- **真实可用性验证**：对每个候选 IP 做完整 TLS 握手（SNI = 目标域名、校验证书），不是只 ping 一下。握手成功才算“可用”，并记录握手耗时用于排序。
- **多源候选 IP**：阿里 DoH（`dns.alidns.com`）+ DNSPod DoH（`doh.pub`）+ 本地 DNS + 内置 IP 池，内网 DNS 被污染也能拿到好 IP。
- **快**：域名之间并发、IP 之间并发（信号量限流），全量 16 个域名一般 **5～10 秒** 跑完。
- **不会写坏 hosts**：某个域名本轮全部握手失败时，自动沿用上一次写入的记录；写入走「临时文件 + rename」原子替换；区块有固定标记，反复运行只会有一个区块。
- **随时可回滚**：界面上「恢复默认」一键移除工具写入的记录，并把被停用的旧记录还原；首次运行还会把原 hosts 备份为 `hosts.githubhelper.bak`。
- **纯 Go 标准库**：无第三方依赖、无 CGO，编译产物单文件，exe 约 6 MB。

## 下载

到 [Releases](https://github.com/qimchow/github-access-helper/releases/latest) 下载 `GitHubAccessHelper.exe`，双击即用。

> 首次启动会请求管理员权限（写 hosts 必需），同意后浏览器会自动打开工具界面。

## 使用

1. 双击 exe → UAC 弹窗选「是」。
2. 浏览器自动打开 `http://127.0.0.1:<随机端口>/`。
3. 点 **一键优化（测速 + 写入）**，等几秒看表格里每个域名的优选 IP 和延迟。
4. 打开 GitHub 验证效果；以后想换更快 IP 再点一次即可。

界面上还有：**仅测速**（只看不写）、**恢复默认**（回滚 hosts）、**自动刷新**（30 分钟 / 1 / 3 / 6 小时）、退出工具。

## 它做了什么

```text
候选 IP 收集            真实 TLS 握手测速              写入 hosts
DoH(阿里/DNSPod) ─┐                                  ┌─ 托管区块
本地 DNS ──────────┼─→ 并发握手 :443 + SNI 校验 ─→ 排序 ─┼─ 原子替换
内置 IP 池 ────────┘       记录握手耗时              └─ ipconfig /flushdns
```

hosts 里只动下面这块，其余内容原样保留：

```text
# >>> GitHubHelper BEGIN >>>
# 由 GitHub 访问助手 自动生成 · 2026-12-20 11:49:09
# 请不要手动编辑此区块；如需还原请点击工具里的「恢复默认」
20.205.243.166                         github.com
140.82.116.6                           api.github.com
...
# <<< GitHubHelper END <<<
```

覆盖的域名（16 个）：`github.com`、`api.github.com`、`gist.github.com`、`codeload.github.com`、`raw.githubusercontent.com`、`gist.githubusercontent.com`、`objects.githubusercontent.com`、`release-assets.githubusercontent.com`、`media.githubusercontent.com`、`avatars.githubusercontent.com`、`camo.githubusercontent.com`、`user-images.githubusercontent.com`、`private-user-images.githubusercontent.com`、`github.githubassets.com`、`assets-cdn.github.com`、`collector.github.com`。

## 代码结构

| 文件 | 作用 |
| --- | --- |
| `main.go` | DoH 解析、候选汇总、TLS 握手测速、hosts 读写与托管区块、本地 HTTP 服务 |
| `ui.go` | 单文件前端（原生 JS，轮询 `/api/state`） |
| `icon/icon.go` | 用代码绘制图标（圆角底板 + 白色尖括号 + 青色通道箭头），可导出 PNG / 多尺寸 ICO |
| `brand.go` | 网页 favicon（复用 `icon` 包） |
| `platform_windows.go` | 提权、hosts 路径、单实例互斥体、刷新 DNS、无控制台启动 |
| `platform_unix.go` | 非 Windows 平台桩实现，方便本地调试逻辑 |
| `tools/makeico` | 生成 `assets/logo.ico`，供 rsrc 嵌入 exe 图标 |

## 自己编译

```powershell
go run ./tools/makeico -o assets/logo.ico
go install github.com/akavel/rsrc@latest
rsrc -ico assets/logo.ico -o rsrc_windows_amd64.syso
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/GitHubAccessHelper.exe .
```

`-H windowsgui` 让程序不弹控制台；图标通过 `.syso` 资源文件嵌入。

## 自动发布

推送到 `main` 分支、推 `v*` tag、或在 Actions 页面手动 Run workflow，都会在 `windows-latest` 上自动编译并发布到 Releases（见 `.github/workflows/build.yml`）。

## 注意

- 本工具只改本机 hosts，不代理、不加密、不上传任何数据；所有测速都在本机完成。
- IP 是动态的，网络环境变化（尤其是新运营商、跨国网络）后建议重新跑一次。
- 如果开了公司 VPN / 安全软件，可能会拦住 hosts 写入或 `ipconfig /flushdns`，需手动放行。
- 仅用于改善自己电脑的访问体验，请遵守当地法律法规与目标网站的使用条款。
