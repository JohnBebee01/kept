#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

echo "==> Checking iOS SDK availability..."
if ! xcrun --sdk iphoneos --show-sdk-path >/dev/null 2>&1; then
  cat >&2 << 'MSG'
ERROR: 未检测到 iOS SDK (iphoneos)。当前环境仅安装了 CommandLineTools，无法生成 .ipa。

请先完成以下任一步骤：
  1. 从 App Store 安装 Xcode，然后执行：
     sudo xcode-select -s /Applications/Xcode.app/Contents/Developer
     sudo xcodebuild -runFirstLaunch
  2. 确认 SDK 就绪：
     xcrun --sdk iphoneos --show-sdk-path

完成后重新运行：
  ./scripts/build-ipa.sh
  # 如需指定真机签名描述文件（App Store / Ad Hoc / Development）：
  # IOS_SIGN="Apple Development: Your Name (TEAMID)" IOS_PROFILE=/path/to/profile.mobileprovision ./scripts/build-ipa.sh
  # 如仅需无签名测试包（供 AltStore / SideStore / TrollStore 自签）：
  # UNSIGNED=1 ./scripts/build-ipa.sh
MSG
  exit 1
fi

ARGS=(-target ios)
if [[ -n "${IOS_SIGN:-}" ]]; then
  ARGS+=(-sign "$IOS_SIGN")
fi
if [[ -n "${IOS_PROFILE:-}" ]]; then
  ARGS+=(-profile "$IOS_PROFILE")
fi

echo "==> Building Kept iOS package via NSGo..."
go tool nsgo build "${ARGS[@]}" ./cmd/kept

if [[ "${UNSIGNED:-0}" == "1" ]]; then
  APP_PATH="$(find "$ROOT_DIR/dist" -maxdepth 3 -name "Kept.app" -path "*ios*" | head -n 1 || true)"
  if [[ -n "$APP_PATH" ]]; then
    PAYLOAD_DIR="$(mktemp -d)"
    mkdir -p "$PAYLOAD_DIR/Payload"
    cp -R "$APP_PATH" "$PAYLOAD_DIR/Payload/"
    OUT_IPA="$ROOT_DIR/dist/releases/kept-unsigned-ios.ipa"
    mkdir -p "$(dirname "$OUT_IPA")"
    (cd "$PAYLOAD_DIR" && zip -qry "$OUT_IPA" Payload)
    rm -rf "$PAYLOAD_DIR"
    echo "==> Unsigned IPA ready: $OUT_IPA"
  fi
fi

echo "==> Done! Check dist/releases/ for .ipa output."
ls -lh "$ROOT_DIR/dist/releases/" 2>/dev/null || true
