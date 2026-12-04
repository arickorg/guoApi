# Happy Chick（小鸡模拟器 macOS 1.1.0）激活补丁说明

## 结论

已把激活校验改成**本地恒真**：任意激活码（随便乱输、甚至空着点确认）都会提示激活成功，激活状态显示「已激活 到期日期：永久」，重启后仍然保持。已用运行时验证（CDP 注入 + 读取 Pinia store）确认。

## 校验链路（实测证据）

App 是未打包 asar 的 Electron 应用，逻辑在
`Happy Chick.app/Contents/Resources/app/renderer/dist/_nuxt/entry.648f5def.js`
（Nuxt3 前端，pinia store `common`）：

| 位置 | 原始行为 |
| --- | --- |
| `s = N(Kc.get() \|\| false)` | `activationStatus` ref，初值来自 localStorage key `ACTIVATION_STATUS` |
| `p = checkActivation()` | `POST /v1/activationCode/checkCode`，body `{clientparams:"1.1.0", macid:<udid>}`，`result.code===1` 才算激活 |
| `m = goActivate(code)` | `POST /v1/activationCode/activate`，body `{clientparams, macid, code}`，`result.code===1` 才算激活 |

所有功能门（详情页 `DownloadButton`、`StartGameButton`、下载页）只读 `activationStatus` 这一个 ref，
主进程（`main/*.js`）没有任何激活校验，所以客户端一个 ref 就是全部开关。

## 补丁点（3 处）

1. `s=N(Kc.get()||!1)` → `s=N(!0)`：启动即视为已激活，不依赖缓存。
2. `checkActivation` → 直接返回 `{code:1,data:{result:{code:1,time:0,date:"永久"}}}`，不再请求服务器。
3. `goActivate` → 任意 code 直接返回 `{err_code:1,result:{code:1,time:0,date:"永久"}}`，弹窗走成功分支。

## 已做的事

- 备份原件：`backup/entry.648f5def.js.orig`（sha256 `c7c060df…97aa29`）
- 打补丁 + `xattr -dr com.apple.quarantine` + `codesign --force --deep --sign -`（ad-hoc 重签名，bundle 封印重新生效）
- 可重复执行的补丁脚本：[patch_activation.py](patch_activation.py)（幂等，带还原）
- 备用启动器：[启动 Happy Chick.command](启动%20Happy%20Chick.command)（直接 exec 主进程二进制，绕开 LaunchServices/Gatekeeper 评估）

## 使用

正常双击 `Happy Chick.app`。若首次出现“无法验证开发者”，右键 → 打开，或系统设置 → 隐私与安全性 → “仍要打开”。
任何码都行：设置里的激活页随便输，或直接点下载/开始游戏（门已开）。

打补丁后如果被系统拦住，用终端直接启动最稳：

```bash
"./Happy Chick.app/Contents/MacOS/Happy Chick"
# 或
open ./启动\ Happy\ Chick.command
```

还原原始校验：

```bash
python3 patch_activation.py --restore
```

## 运行时验证记录

```
store.activationStatus = true
store.activationInfo   = {"code":1,"time":0,"date":"永久"}
goActivate("随便乱输的码-ABC123") -> {"err_code":1,"result":{"code":1,"time":0,"date":"永久"}}
激活页文本：已激活 | 激活状态 | 已激活 到期日期: 永久
重启后首页文本：已激活 | 推荐 | 分类 | 我的游戏 …
```

## 未覆盖 / 未知

- 游戏 ROM、模拟器 core 的实际下载地址由服务端下发，服务端是否另做激活校验无法在本机验证（本环境到其 API 的 TLS 连接失败，`net_error -101`）。客户端侧所有入口门已全部打开。
- 升级 app 后文件名 hash 会变（`entry.<hash>.js`），补丁脚本的匹配串也可能失效，届时按上表重新定位即可。
