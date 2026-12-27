#!/bin/bash
# Android 正式打包脚本（fyne release + bundletool）。
#
# 安全说明：签名密码不再硬编码在脚本中，改由环境变量提供。
#   KEYSTORE_PASS  keystore 与 key 的密码（必需）
# 可选覆盖项：
#   ARCH           目标架构：arm64（默认）或 amd64
#   APP_VERSION    应用版本号
#   APP_BUILD      版本代码（整数，需递增）
#   KEY_ALIAS      密钥别名
#   KEYSTORE       keystore 文件路径
#
# 用法: KEYSTORE_PASS=xxx ./build.sh [arm64|amd64]
set -euo pipefail

: "${KEYSTORE_PASS:?请设置环境变量 KEYSTORE_PASS（keystore 密码），例如 KEYSTORE_PASS=xxx ./build.sh}"

ARCH="${1:-arm64}"
APP_VERSION="${APP_VERSION:-1.1.5}"
APP_BUILD="${APP_BUILD:-11}"
KEY_ALIAS="${KEY_ALIAS:-memory-calc-alias}"
KEYSTORE="${KEYSTORE:-upload-keystore.jks}"

export ANDROID_HOME="${ANDROID_HOME:-$HOME/android-sdk}"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$HOME/android-ndk-r25c}"
export PATH="$PATH:$(pwd)"

rm -f MemoryCalculator.aab MemoryCalculator.apks MemoryCalculator.apk

fyne release -os "android/$ARCH" \
             -app-id com.gzjjj.memorycalculator \
             -icon Icon.png \
             -keystore "$KEYSTORE" \
             -keystore-pass "$KEYSTORE_PASS" \
             -key-pass "$KEYSTORE_PASS" \
             -app-version "$APP_VERSION" \
             -app-build "$APP_BUILD" \
             -key-name "$KEY_ALIAS" \
             -name MemoryCalculator

./bundletool build-apks --bundle=MemoryCalculator.aab \
                        --output=MemoryCalculator.apks \
                        --mode=universal \
                        --ks="$KEYSTORE" \
                        --ks-pass="pass:$KEYSTORE_PASS" \
                        --ks-key-alias="$KEY_ALIAS" \
                        --key-pass="pass:$KEYSTORE_PASS"

unzip -p MemoryCalculator.apks universal.apk > MemoryCalculator.apk

echo "打包完成：MemoryCalculator.apk ($ARCH, v$APP_VERSION build $APP_BUILD)"