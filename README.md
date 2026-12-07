# BIPT 校园网助手（Windows）

北京石油化工学院（BIPT）校园网自动认证客户端，认证网关默认 `http://210.31.32.126`。
底层协议（深澜 srun `srun_bx1`）移植自 [zu1k/srun](https://github.com/zu1k/srun)，上层是原生 Windows 桌面程序：**图形界面 + 托盘常驻 + 开机静默启动 + 断线自动重连 + 单文件安装包**。

- 无运行时依赖：单个 `BIPTSrun.exe`（约 10 MB），不需要 .NET / Python / 浏览器内核
- 安装包按当前用户安装（不需要管理员权限），写入 `%LOCALAPPDATA%\Programs\BIPTSrun`
- 密码用 Windows DPAPI 加密后落盘，只有当前 Windows 账户能解开

## 功能

| 功能 | 说明 |
| --- | --- |
| 自动认证 | 填好账号密码点「保存并登录」，或后台自动探测后登录 |
| 断线自动重连 | 默认每 15 秒探测一次联网状态，掉线立即重新认证；连续失败按 5s/10s/20s… 退避，最长 60s |
| 系统托盘 | 关窗口不退出，缩到托盘；托盘图标四种状态色（绿=已连接／灰=未连接／橙=认证中／红=异常） |
| 开机静默启动 | 随 Windows 登录启动，直接进托盘，不弹窗 |
| 密码加密 | DPAPI（当前用户）加密，换机器/换账户无法解密，需要重新输入 |
| 单实例 | 重复双击只会把已有窗口叫到前面，不会跑出第二个进程 |
| 本地日志 | 按天切分，保留最近 7 天，界面内可查看 |

## 快速开始

1. 运行 `BIPTSrun-Setup-1.0.0.exe`，一路下一步（默认勾选「开机自动启动」和「创建桌面快捷方式」）。
2. 首次启动会直接弹出设置窗口（没填账号时不会静默进托盘）。
3. 填写：
   - **认证网关**：默认 `http://210.31.32.126`，一般不用改
   - **学号 / 密码**：校园网账号
   - **ac_id**：BIPT 实测为 `4`，程序已写入默认值；换网关时可点「测试连接」自动探测
   - **本机 IP**：留「自动识别」即可；多网卡（有线/无线/虚拟网卡）导致识别错时，可指定网卡 IPv4
4. 点「测试连接」确认能连上网关，再点「保存并登录」，状态变绿即成功。
5. 勾选「开机自动启动」，然后关窗口即可——程序会缩到托盘继续守护。

免安装：直接下载 `BIPTSrun.exe` 放到任意目录运行，效果相同，只是没有开始菜单/卸载项。

## 命令行参数

| 参数 | 作用 |
| --- | --- |
| （无） | 正常启动，显示窗口 |
| `--silent` | 静默启动：直接进托盘（开机自启用这个）；若已有实例在跑则直接退出 |
| `--version` | 弹出版本号 |

## 文件位置

| 内容 | 路径 |
| --- | --- |
| 配置 | `%APPDATA%\BIPTSrun\config.json` |
| 日志 | `%APPDATA%\BIPTSrun\logs\app-YYYY-MM-DD.log` |
| 诊断日志 | `%APPDATA%\BIPTSrun\boot.log`（排查启动问题时看这个） |
| 托盘/程序图标缓存 | `%APPDATA%\BIPTSrun\icons\` |
| 程序本体 | `%LOCALAPPDATA%\Programs\BIPTSrun\BIPTSrun.exe` |
| 开机自启 | `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` → `BIPTSrun` |

配置文件可手改（改完重启程序生效）：

```json
{
  "server": "http://210.31.32.126",
  "username": "2023000001",
  "password_enc": "…DPAPI 密文…",
  "ac_id": 4,
  "check_interval_sec": 15,
  "auto_reconnect": true,
  "notify": true,
  "double_stack": false,
  "retry_times": 3
}
```

`ip` 留空表示自动识别。`password_plain` 仅在 DPAPI 不可用时作为兜底出现。

## 从源码构建

需要 Go 1.21+；打包安装程序还需要 NSIS 3.x。

```bash
# Linux / macOS 交叉编译（推荐）
./build.sh              # 出 exe + 安装包
./build.sh exe          # 只出 exe
```

```bat
rem Windows 本机
build.bat
```

手工命令：

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/BIPTSrun.exe .
makensis installer/BIPTSrun.nsi      # 产物 dist/BIPTSrun-Setup-1.0.0.exe
```

图标不放在仓库里（二进制不便维护），由 `scripts/gen_icons.py`（Pillow）按代码现画：`./build.sh` 发现 `assets/*.ico` 缺失就会自动生成，再用 `go-winres` 生成带图标与版本信息的 `rsrc_windows_amd64.syso`。改图标就改这个脚本。

仓库自带 GitHub Actions（`.github/workflows/build.yml`）：推送到 `main` 会自动跑协议单元测试、编译 exe 与安装包并保存为 artifact；在 Actions 页面手动 Run workflow 并填版本号（勾上 publish），即可自动创建带附件的 Release。

## 目录结构

```
main.go              入口：解析参数、单实例、锁定 UI 线程
app.go               状态机 / 后台监控循环 / 登录登出 / 退避重试
ui.go                walk 窗口与控件、事件绑定
tray.go              托盘图标与右键菜单
config.go            配置读写、DPAPI 加解密封装
logger.go            按天切分日志
assets.go            图标资源释放与加载
diag_windows.go      boot.log 诊断输出
autostart_windows.go HKCU Run 键开关
instance_windows.go  单实例 + 本机 TCP 58931 指令通道（show / login）
dpapi_windows.go     Windows DPAPI 加解密
srun/client.go       深澜协议：challenge / xEncode / chksum / login / logout / 探活
srun/xencode.go      XXTEA + 自定义 Base64
srun/client_test.go  协议向量测试（与前端 JS 逐字节一致）
installer/BIPTSrun.nsi  NSIS 安装脚本
scripts/gen_icons.py  按需生成 app.ico 与四个托盘状态图标
.github/workflows/build.yml  CI：测试 / 编译 / 打包 / 发 Release
```

## 协议实现要点（便于排查）

1. `GET /cgi-bin/get_challenge?callback=sdu&username=&ip=&_=` 取 token；首次不带 IP 时，服务端会回 `client_ip`/`online_ip`，用于自动识别本机 IP。
2. `hmd5 = HMAC-MD5(key=token, msg=password)` 取十六进制。
3. `info = {"username","password","ip","acid","enc_ver":"srun_bx1"}`（字段顺序固定，紧凑 JSON）→ XXTEA(key=token) → 自定义字母表 Base64 → 加前缀 `{SRBX1}`。
4. `chksum = SHA1(join(["",username,hmd5,acid,ip,n,type,info], token))`。
5. 登录 `GET /cgi-bin/srun_portal?action=login&…&password={MD5}hmd5&info=…&chksum=…`。
6. 判定：返回非空 `access_token` 即成功；`error` 为 `ip_already_online_error / ip_already_online / already_online` 也按成功处理（常见于手机已登录、或本机刚重连）。

`srun/client_test.go` 里的向量由前端 JS 直接翻译的参考实现生成，改协议代码后跑 `go test ./srun` 应保持全绿。

## 已知情况

- 本项目在 BIPT 实网环境验证通过：登录返回 `ip_already_online_error`，状态正常变为「已连接」。
- 登录网关 `210.31.32.126` 仅校园网内可达，非校园网环境下「测试连接」会提示不可达，属正常现象。

## 许可

协议实现移植自 [zu1k/srun](https://github.com/zu1k/srun)（GPL-3.0），因此本项目整体按 **GPL-3.0** 发布，见 `LICENSE`。
仅供校内个人网络接入使用，请遵守学校网络管理规定；账号密码只保存在本机，不会上传到任何第三方。
