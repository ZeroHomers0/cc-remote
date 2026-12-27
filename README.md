# CC Remote

[![Windows build](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml/badge.svg)](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml)

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/ZeroHomers0/cc-remote)

[下载 Windows x64 客户端](https://github.com/ZeroHomers0/cc-remote/releases/latest/download/CC-Remote.exe) · [版本与校验值](https://github.com/ZeroHomers0/cc-remote/releases/latest)

在安卓 Edge 上查看和切换自己 Windows 电脑里的 CC Switch 供应商。每个部署连接一台电脑。Windows 端沿用 CC Switch 快捷方式，退出 CC Switch 就断开连接。适用于 CC Switch 4.0.62 中文界面和默认数据目录。

## 1. 部署自己的 Worker

点击上方 **Deploy to Cloudflare**，登录 Cloudflare 并授权克隆仓库。按提示创建项目，Wrangler 会配置 SQLite Durable Object 和静态资源。使用分配的 workers.dev 网址即可，无需购买域名。

设置 **RELAY_SECRET**。用密码管理器生成至少 32 个随机字符，建议 64 位随机十六进制。只允许 32 到 128 个非空格可打印 ASCII 字符。每台电脑独立使用一份。请保存到密码管理器，勿填写 Cloudflare API 令牌。若部署时未提示，在 Worker 设置的「变量和机密」中新增同名 Secret 并部署。复制自己的 HTTPS 网址。

本地开发部署可运行 `npm ci`、`npx wrangler login`、`npm run deploy`、`npx wrangler secret put RELAY_SECRET`。目标账户需要支持 Workers 和 SQLite Durable Objects。先配置 workers.dev 子域名，或自行给 Worker 绑定自定义域名。首次部署没有配置密钥时，所有中转请求均被拒绝。

## 2. 连接 Windows 电脑

1. 打开 CC Switch，启用需要管理的应用并配置供应商。同一应用内请使用不同的卡片名称。保留当前用户的桌面或开始菜单 CC Switch 快捷方式，名称应为 CC Switch，目标为原始 cc-switch.exe。
2. [下载 CC-Remote.exe](https://github.com/ZeroHomers0/cc-remote/releases/latest/download/CC-Remote.exe)，检查来源和 SHA256。文件未做代码签名。双击后填入自己部署的 Worker 网址和同一个 RELAY_SECRET。请核对网址，程序会向该地址发送连接密钥。
3. 安装程序在当前用户的 %LOCALAPPDATA%\CCRemote 下安装后台组件，备份并更新原有快捷方式。连接成功后显示一次性二维码。以后从原快捷方式启动即可，无需单独启动后台。直接运行原始 EXE 或旧任务栏固定项会绕过组件。
4. 用安卓手机扫码并在 Edge 打开，点击「安装到主屏幕」。二维码五分钟内有效，重新生成会作废上一张，成功配对后换成 30 天设备凭据。不要分享二维码或含 #pair 的链接。不同域名、浏览器和旧版本均需重新配对。

## 3. 使用与维护

手机顶部列出已启用且配置了供应商的应用。点应用名查看或切换卡片，操作会同步选中电脑端相应页面。单选应用可切换供应商，共存应用按原生卡片操作添加或启用，不自动移除其他配置。需要路由、二级菜单选模型或另行确认的操作可能需要在电脑上完成。已实测 Claude Code 和 Codex 卡片读取，其他应用取决于 CC Switch 当前版本的界面。

电脑需保持登录、联网且 CC Switch 正在运行。主窗口可以隐藏到托盘。页面刷新读取卡片上的额度，按两个周期剩余百分比的较低值排序，当前供应商置顶。切换通过 Windows UI Automation 调用原按钮，再以界面和只读数据库交叉确认。不要在 Agent 运行中切换。现有 Codex 或 T3 Code 进程可能需要重启才能使用新登录。

以下命令可在 Windows PowerShell 中分别运行。

```powershell
$app = "$env:LOCALAPPDATA\CCRemote\cc-remote.exe"
# 重新生成二维码
Start-Process $app -ArgumentList pair -Wait
Start-Process "$env:LOCALAPPDATA\CCRemote\pair.png"
# 手机遗失时撤销所有设备
Start-Process $app -ArgumentList revoke -Wait
```

手机更多菜单可以解除本机配对。卸载请在**下载目录**用 `.\CC-Remote.exe remove` 恢复快捷方式、撤销设备并停止后台。保留本地配置。需要彻底删除时再移除本地数据目录和自己创建的 Worker。连接失败请查看 %LOCALAPPDATA%\CCRemote\status.log，检查密钥、网址、系统时间和网络。更新密钥后请重跑安装并重新扫码。

## 4. 安全边界

- Worker 提供公开的静态界面，未配对的浏览器无法读取账号。电脑主动发起 WSS 连接，无本机 Web 监听。Worker 验证连接密钥和手机中转票据，Durable Object 将密文交给这台电脑。
- 配对和手机凭据存在 Windows 本地 SQLite，密钥由当前 Windows 用户的 DPAPI 保护。手机凭据存在浏览器本地存储。手机和电脑用 AES-256-GCM 加密请求和回复，电脑校验时间与重复消息。仅开放配对、卡片读取、供应商操作、解除配对。供应商显示名称会在已配对设备上显示，不要把密钥写进名称。不会将 GPT 登录文件发送到云端。
- 使用者必须信任提供前端脚本的 Worker 和仓库代码。修改前端的管理员能接触浏览器端数据。请仅部署到自己的账户，避免不受信任的脚本和自动更新。

## 5. 构建及分享

[Windows build](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml) 在推送分支、向 main 提交 PR 或手动运行时执行测试和构建。在成功运行的 Artifacts 区域下载 Windows x64 程序和 SHA256 校验文件，保留 14 天。日常构建不发布正式版，也不会部署到 Cloudflare。普通用户请使用上方的正式版下载链接。

Windows x64、Go 1.27、Node 24、Edge。项目根目录执行：

```powershell
npm ci
npm run test:ui
go test ./...
go vet ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o CC-Remote.exe .
```

仓库发布到 GitHub 后，推送形如 v2.0.0 的版本标签，Actions 会构建 EXE 并在 Release 说明里用实际仓库 URL 生成部署按钮。只分享源码和构建产物，绝不上传运行数据、配对图、密钥或 .dev.vars。
