#!/usr/bin/env bash
# 一键构建：Windows 可执行文件 + NSIS 安装包
# 用法：./build.sh            （在 Linux / macOS 上交叉编译）
#      ./build.sh exe        （只出 exe，不打包）
set -euo pipefail
cd "$(dirname "$0")"

VERSION=$(sed -n 's/.*appVersion *= *"\(.*\)"/\1/p' app.go | head -1)
[ -n "$VERSION" ] || { echo "无法从 app.go 读取 appVersion"; exit 1; }
echo "==> 版本 $VERSION"

mkdir -p dist

# 0) 图标：仓库里不存二进制，缺了就按脚本现生成（需 Pillow）
if [ ! -f assets/app.ico ] || [ ! -f assets/tray_online.ico ]; then
  echo "==> 生成图标资源"
  python3 scripts/gen_icons.py
fi

# 1) Windows 资源：图标 + 版本信息 + gui 清单
if command -v go-winres >/dev/null 2>&1; then
  echo "==> 生成 Windows 资源"
  go-winres simply --arch amd64 \
    --icon assets/app.ico --manifest gui \
    --file-description "BIPT 校园网助手" --product-name "BIPT 校园网助手" \
    --product-version "$VERSION" --file-version "$VERSION" \
    --original-filename BIPTSrun.exe \
    --copyright "Protocol port based on zu1k/srun (GPL-3.0)"
else
  echo "==> 未找到 go-winres，沿用仓库内已有的 rsrc_windows_amd64.syso"
fi

# 2) 编译（无 CGO 交叉编译，GUI 子系统，不带控制台窗口）
echo "==> 编译 BIPTSrun.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/BIPTSrun.exe .
ls -lh dist/BIPTSrun.exe

# 3) 打包安装程序
if [ "${1:-}" = "exe" ]; then
  echo "==> 已跳过打包"; exit 0
fi
if command -v makensis >/dev/null 2>&1; then
  echo "==> 打包安装程序"
  makensis -V2 installer/BIPTSrun.nsi
  ls -lh "dist/BIPTSrun-Setup-$VERSION.exe"
else
  echo "!! 未找到 makensis（apt install nsis），已跳过安装包"
fi
