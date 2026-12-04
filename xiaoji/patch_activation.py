#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Happy Chick (小鸡模拟器 macOS / Electron 1.1.0) 激活校验本地化补丁。

原理（静态分析结论，全部来自 renderer/dist/_nuxt/entry.648f5def.js）：
  store "common" (qN) 中：
    s = N(Kc.get() || false)            # activationStatus，本地缓存 key: ACTIVATION_STATUS
    p = checkActivation()               # POST /v1/activationCode/checkCode {clientparams, macid}
    m = goActivate(code)                # POST /v1/activationCode/activate   {clientparams, macid, code}
  服务端返回 result.code === 1 才算激活成功；客户端所有功能门（DownloadButton /
  StartGameButton / download 页）都只读 activationStatus 这个 ref。

本补丁把三处改成「本地恒真」：
  1. s 初始值恒为 true        # 启动即已激活，不再依赖缓存/网络
  2. p 不再请求服务器，直接返回 code:1 / time:0（永久）
  3. m 不再请求服务器，任意激活码（含空串）都返回 err_code:1 / result.code:1

用法：
  python3 patch_activation.py [--app "/path/to/Happy Chick.app"]
  python3 patch_activation.py --restore      # 从 backup/ 还原并重新签名

修改后必须重新做 ad-hoc 签名，否则 bundle 封印失效，Finder 双击会被 Gatekeeper 拦。
"""
import argparse
import os
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_APP = os.path.join(HERE, "Happy Chick.app")
REL = "Contents/Resources/app/renderer/dist/_nuxt/entry.648f5def.js"
BACKUP_DIR = os.path.join(HERE, "backup")

OLD_INIT = "s=N(Kc.get()||!1)"
NEW_INIT = "s=N(!0)"

OLD_CHECK = (
    'p=async()=>{const _={clientparams:o.value,macid:n.value},'
    'S=await qt.post(Dt.CHECK_ACTIVATION,_);'
    'return s.value=S.data.result.code===1,'
    'Kc.set(S.data.result.code===1?"true":"false"),l.value=S.data.result,'
    'l.value.time&&(l.value.time===0?l.value.date=e("set.permanent"):'
    'l.value.date=Z1(new Date(l.value.time*1e3))),S}'
)
NEW_CHECK = (
    'p=async()=>{const S={code:1,msg:"ok",data:{result:{code:1,time:0,'
    'date:e("set.permanent"),err_msg:""}}};'
    'return s.value=!0,Kc.set("true"),l.value=S.data.result,S}'
)

OLD_ACT = (
    'm=async _=>{const S={clientparams:o.value,macid:n.value,code:_},'
    '$=await qt.post(Dt.ACTIVATION,S);'
    'return s.value=$.data.result.code===1,'
    'Kc.set($.data.result.code===1?"true":"false"),$}'
)
NEW_ACT = (
    'm=async _=>{const $={code:1,msg:"ok",data:{err_code:1,err_msg:"",'
    'result:{code:1,time:0,date:e("set.permanent")}}};'
    'return s.value=!0,Kc.set("true"),l.value=$.data.result,$}'
)

PATCHES = [
    ("init  (activationStatus 初值)", OLD_INIT, NEW_INIT),
    ("check (checkActivation)", OLD_CHECK, NEW_CHECK),
    ("activate (goActivate)", OLD_ACT, NEW_ACT),
]


def resign(app_path):
    if sys.platform != "darwin":
        return
    subprocess.run(["xattr", "-dr", "com.apple.quarantine", app_path],
                   check=False, capture_output=True)
    r = subprocess.run(["codesign", "--force", "--deep", "--sign", "-", app_path],
                       capture_output=True, text=True)
    print(f"[sign] ad-hoc 重签名 rc={r.returncode} {r.stderr.strip()[:200]}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--app", default=DEFAULT_APP, help="Happy Chick.app 路径")
    ap.add_argument("--restore", action="store_true", help="还原原始 bundle 文件")
    ap.add_argument("--no-sign", action="store_true", help="跳过重签名")
    args = ap.parse_args()

    app = os.path.abspath(args.app)
    target = os.path.join(app, REL)
    if not os.path.isfile(target):
        sys.exit(f"[!] 找不到目标文件: {target}")

    os.makedirs(BACKUP_DIR, exist_ok=True)
    backup = os.path.join(BACKUP_DIR, "entry.648f5def.js.orig")

    if args.restore:
        if not os.path.isfile(backup):
            sys.exit("[!] 没有找到备份，无法还原")
        shutil.copy2(backup, target)
        print("[+] 已还原原始文件")
        if not args.no_sign:
            resign(app)
        return

    if not os.path.isfile(backup):
        shutil.copy2(target, backup)
        print(f"[+] 备份原始文件 -> {backup}")

    src = open(target, encoding="utf-8").read()
    changed = False
    for name, old, new in PATCHES:
        if new in src:
            print(f"[=] {name}: 已打过补丁，跳过")
            continue
        n = src.count(old)
        if n != 1:
            sys.exit(f"[!] {name}: 匹配 {n} 次（期望 1），版本可能不同，终止")
        src = src.replace(old, new)
        changed = True
        print(f"[+] {name}: 已替换")

    if changed:
        open(target, "w", encoding="utf-8").write(src)
        print("[+] 写入完成:", target)
        if not args.no_sign:
            resign(app)
    else:
        print("[=] 无改动")


if __name__ == "__main__":
    main()
