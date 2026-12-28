#!/usr/bin/env bash
set -euo pipefail

APP_PATH="${1:?Usage: $0 /path/to/Kept.app}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
STORYBOARD="$ROOT_DIR/cmd/kept/assets/LaunchScreen.storyboard"
LAUNCH_PNG="$ROOT_DIR/cmd/kept/assets/Launch.png"

if [[ ! -d "$APP_PATH" ]]; then
  echo "ERROR: app bundle not found: $APP_PATH" >&2
  exit 1
fi

cp "$LAUNCH_PNG" "$APP_PATH/Launch.png"
rm -rf "$APP_PATH/LaunchScreen.storyboardc"
ibtool --compile "$APP_PATH/LaunchScreen.storyboardc" "$STORYBOARD"

PLIST="$APP_PATH/Info.plist"
/usr/libexec/PlistBuddy -c "Delete :UILaunchScreen" "$PLIST" 2>/dev/null || true
/usr/libexec/PlistBuddy -c "Delete :UILaunchStoryboardName" "$PLIST" 2>/dev/null || true
/usr/libexec/PlistBuddy -c "Add :UILaunchStoryboardName string LaunchScreen" "$PLIST"

echo "==> Patched LaunchScreen.storyboardc into $APP_PATH"
