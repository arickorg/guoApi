#!/bin/bash
# 直接 exec 主进程二进制，绕过 LaunchServices/Gatekeeper 评估
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/Happy Chick.app/Contents/MacOS/Happy Chick" >/tmp/happychick.log 2>&1
