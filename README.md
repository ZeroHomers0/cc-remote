# CC Remote

[![Windows build](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml/badge.svg)](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml)

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/ZeroHomers0/cc-remote)

[下载 Windows x64 客户端](https://github.com/ZeroHomers0/cc-remote/releases/latest/download/CC-Remote.exe) · [版本与校验值](https://github.com/ZeroHomers0/cc-remote/releases/latest)

在安卓 Edge 上查看和切换自己 Windows 电脑里的 CC Switch 供应商。同一个 Worker 可连接多台电脑，每台电脑也可授权多台手机。Windows 端沿用 CC Switch 快捷方式，退出 CC Switch 就断开连接。适用于 CC Switch 4.0.62 中文界面和默认数据目录。

## 1. 部署自己的 Worker

点击上方 **Deploy to Cloudflare**，登录 Cloudflare 并授权克隆仓库。按提示创建项目，Wrangler 会配置 SQLite Durable Object 和静态资源。使用分配的 workers.dev 网址即可，无需购买域名。

设置 **RELAY_SECRET**。用密码管理器生成至少 32 个随机字符，建议 64 位随机十六进制。只允许 32 到 128 个非空格可打印 ASCII 字符。每台电脑独立使用一份。请保存到密码管理器，勿填写 Cloudflare API 令牌。若部署时未提示，在 Worker 设置的「变量和机密」中新增同名 Secret 并部署。复制自己的 HTTPS 网址。

本地开发部署可运行 `npm ci`、`npx wrangler login`、`npm run deploy`、`npx wrangler secret put RELAY_SECRET`。目标账户需要支持 Workers 和 SQLite Durable Objects。先配置 workers.dev 子域名，或自行给 Worker 绑定自定义域名。首次部署没有配置密钥时，所有中转请求均被拒绝。

## 2. 连接 Windows 电脑

1. 打开 CC Switch，启用需要管理的应用并配置供应商。同一应用内请使用不同的卡片名称。保留当前用户的桌面或开始菜单 CC Switch 快捷方式，名称应为 CC Switch，目标为原始 cc-switch.exe。
2. [下载 CC-Remote.exe](https://github.com/ZeroHomers0/cc-remote/releases/latest/download/CC-Remote.exe)，检查来源和 SHA256。文件未做代码签名。双击后填入自己部署的 Worker 网址和同一个 RELAY_SECRET。请核对网址，程序会向该地址发送连接密钥。
3. 安装程序在当前用户的 %LOCALAPPDATA%\CCRemote 下安装后台组件，备份并更新原有快捷方式。连接成功后在远程管理小窗内显示一次性二维码和倒计时，无需图片查看器。以后从原快捷方式启动即可，无需单独启动后台。直接运行原始 EXE 或旧任务栏固定项会绕过组件。
4. 用安卓手机扫码并在 Edge 打开，点击「安装到主屏幕」。二维码五分钟内有效，重新生成会作废上一张，成功配对后换成 30 天设备凭据。不要分享二维码或含 #pair 的链接。不同域名、浏览器和旧版本均需重新配对。

## 3. 使用与维护

右键点击 Windows 通知区域的 CC Switch 图标，托盘小窗旁会显示「远程管理」。它跟随小窗显示和隐藏，不修改 CC Switch 程序，也不增加托盘图标。若没有出现，请从安装时更新过的快捷方式启动，确认使用的是新版托盘小窗。

- **手机扫码配对** 在小窗内扫码，点「返回」即可继续管理。每次生成一张新的二维码，已配对的手机不受影响。
- **已配对设备** 在小窗内查看编号和到期时间，有多台时可翻页，点「返回」回到主菜单。对照手机「更多」中的本机编号，可单独解绑，或全部解绑并作废待扫二维码。
- **连接设置** 修改 Worker 地址或连接密钥。地址不变可留空沿用密钥，换地址须重新输入。转交电脑或更改信任范围前请先全部解绑。
- **卸载并清除数据** 确认后恢复快捷方式并删除本机组件和配对数据。手机网站数据和云端 Worker 需要单独清理。

在应用下方选择「直连」「路由」或「聚合」。下划线表示正在查看的页签，「生效中」表示当前连接模式。仅显示桌面提供的页签。浏览会同步切换桌面页签，预览时按卡片和本机配置筛选候选。确认切换时再打开原生模式确认框，核对目标可选后提交。

- 选择「路由」，在目标卡片点「开始路由」并确认。已在路由模式时点「路由到此」。
- 选择「聚合」，选择默认供应商并确认。保留电脑上的聚合成员和子代理设置。
- 选择「直连」，点可用卡片旁的「回到直连」并确认。

同一应用有 4 个或更多供应商时，可点顶部放大镜搜索名称、套餐或标签。断网时保留上次读取的卡片，刷新成功后才能继续切换。切换超时请先刷新核实结果，网页不会自动重试切换。

手机顶部列出已启用且配置了供应商的应用。点应用名查看或切换卡片，操作会同步选中电脑端相应页面。单选应用可切换供应商，共存应用按原生卡片操作添加或启用，不自动移除其他配置。直连模式下，在需要路由的卡片上点「切换」，手机可选「取消」「仍然直连切换」或「开始路由并使用它」。取消不会操作电脑。强制直连可能导致客户端无法使用该供应商，Claude Desktop 不提供此选项。电脑会核对原生提示框中的应用、供应商和按钮，仅执行所选操作。开始路由会改变该应用的连接配置，请保持 CC Switch 运行。路由模式中可用「路由到此」。故障转移队列、二级菜单选模型或额外确认仍需在电脑处理。已实测 Claude Code 和 Codex 卡片读取，其他应用取决于 CC Switch 当前版本的界面。

电脑需保持登录、联网且 CC Switch 正在运行。主窗口可以隐藏到托盘。页面刷新读取卡片上的额度，按桌面顺序显示名称（包括名称中的邮箱）、套餐和可识别的额度或过期提示。进度条按桌面端的「剩余」或「已用」显示，剩余不足 20% 时提示低额度。合并的周、月额度分别显示进度条，倒计时采用桌面端显示的最早重置时间。没有提供额度的卡片不估算剩余量。切换通过 Windows UI Automation 调用原按钮，再以界面和只读数据库交叉确认。不要在 Agent 运行中切换。切换 Codex 账号后，如果 T3 Code 的原对话仍提示额度不足，等当前任务停止，在该对话的命令面板（Windows 默认 Ctrl+K）中选择「重启智能体会话 / Restart agent session」，再发送「继续」。这会保留对话。若旧进程仍使用之前的登录，再退出并重开 T3 Code。

以下命令可在 Windows PowerShell 中分别运行。

```powershell
$app = "$env:LOCALAPPDATA\CCRemote\cc-remote.exe"
# 重新生成二维码
Start-Process $app -ArgumentList pair -Wait
Start-Process "$env:LOCALAPPDATA\CCRemote\pair.png"
# 手机遗失时撤销所有设备
Start-Process $app -ArgumentList revoke -Wait
```

手机更多菜单可以解除本机配对。
### 卸载与数据清理

- 只撤销一台手机时，点手机右上角「更多 → 解除本机配对」。丢失手机可在电脑运行上面的 revoke 命令。
- 卸载并清理 Windows 本机时，双击下载目录中的新版 CC-Remote.exe，选择「卸载并清除本机数据」并确认。也可从下载目录运行 `.\CC-Remote.exe purge`。程序恢复快捷方式、停止后台，删除客户端、设备凭据、连接配置、配对图和日志。保留 CC Switch、应用配置和其他文件。仅卸载并保留连接配置可运行 `.\CC-Remote.exe remove`。
- 手机在 Edge 中清除对应域名的站点数据，再移除主屏幕图标或已安装的 PWA。Windows 卸载不会远程擦除浏览器数据。
- 若不再使用云端，在 Cloudflare 中移除该项目的域名绑定并删除 Worker，核对关联的 Durable Object 和部署集成已清理。不要删除其他服务使用的域名、账户或项目。另行删除下载过的安装包和二维码副本。

连接失败请查看 %LOCALAPPDATA%\CCRemote\status.log，检查密钥、网址、系统时间和网络。更新密钥后请重跑安装并重新扫码。

## 4. 安全边界

- Worker 提供公开的静态界面，未配对的浏览器无法读取账号。电脑主动发起 WSS 连接，无本机 Web 监听。Worker 验证连接密钥和手机中转票据，Durable Object 将密文交给这台电脑。
- 配对和手机凭据存在 Windows 本地 SQLite，密钥由当前 Windows 用户的 DPAPI 保护。手机凭据存在浏览器本地存储。手机和电脑用 AES-256-GCM 加密请求和回复，电脑校验时间与重复消息。仅开放配对、卡片读取、供应商操作、解除配对。供应商显示名称会在已配对设备上显示，不要把密钥写进名称。不会将 GPT 登录文件发送到云端。
- 使用者必须信任提供前端脚本的 Worker 和仓库代码。修改前端的管理员能接触浏览器端数据。请仅部署到自己的账户，避免不受信任的脚本和自动更新。

## 5. 构建及分享

[Windows build](https://github.com/ZeroHomers0/cc-remote/actions/workflows/build.yml) 在推送分支、向 main 提交 PR 或手动运行时执行测试和构建。在成功运行的 Artifacts 区域下载 Windows x64 程序和 SHA256 校验文件，保留 14 天。日常构建不发布正式版，也不会部署到 Cloudflare。普通用户请使用上方的正式版下载链接。

### 项目结构

| 目录 | 用途 |
| --- | --- |
| `cmd/cc-remote/` | Windows 程序入口 |
| `internal/remote/` | 客户端、连接、存储、协议和供应商切换 |
| `internal/remote/windows/` | 随客户端编译的 PowerShell 脚本与 C# 小窗 |
| `web/`、`worker/` | 手机网页与 Cloudflare 中转服务 |
| `scripts/` | 手动配对、生成图标等辅助工具 |
| `tests/desktop/` | Go 单元测试、模拟供应商和本地测试主机 |
| `tests/ui/` | Edge 端到端测试 |

测试代码独立保存在仓库中，不随 Windows 程序或网页发布。运行 `npm test` 可单独检查 Go 逻辑，`npm run test:ui` 会启动本地 Worker 和模拟主机。

Windows x64、Go 1.27、Node 24、Edge。项目根目录执行

```powershell
npm ci
npm run test:ui
go test ./...
go vet ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o CC-Remote.exe ./cmd/cc-remote
```

仓库发布到 GitHub 后，推送形如 v2.0.0 的版本标签，Actions 会构建 EXE 并在 Release 说明里用实际仓库 URL 生成部署按钮。只分享源码和构建产物，绝不上传运行数据、配对图、密钥或 .dev.vars。

## 同一手机管理多台电脑

原有电脑继续使用现有 `RELAY_SECRET`，旧配对会自动出现在网页中。为每台新增电脑生成一条独立密钥。密钥格式为 `ccr1.` 加 64 个小写十六进制字符，可用 Node.js 生成。

```sh
node -e "console.log('ccr1.'+require('node:crypto').randomBytes(32).toString('hex'))"
```

1. 在 Cloudflare Worker 的「设置 → 变量和机密」添加机密 `RELAY_COMPUTERS`，内容是所有新增电脑密钥组成的 JSON 字符串数组。
2. 在每台新增电脑安装新版 CC Remote，使用同一个 Worker 地址和这台电脑独有的密钥。在小窗生成二维码并用手机扫码，网页顶部即可选择电脑。
3. 每部手机分别扫码。解除配对只影响当前选中的电脑；从 `RELAY_COMPUTERS` 移除某台电脑的密钥，会停止该电脑的远程访问。

追加电脑时保留已有密钥。请勿共享电脑密钥或把它提交到仓库。
