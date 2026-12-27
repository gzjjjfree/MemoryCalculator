#!/bin/bash
# Docker (fyne-cross) 调试构建脚本。
#
# 安全说明：签名密码由环境变量 KEYSTORE_PASS 提供，不再硬编码。
# 用法: KEYSTORE_PASS=xxx ./docker_build.sh [arm64|amd64]
set -euo pipefail

: "${KEYSTORE_PASS:?请设置环境变量 KEYSTORE_PASS（keystore 密码）}"

ARCH="${1:-amd64}"
APP_VERSION="${APP_VERSION:-1.0.1}"
APP_BUILD="${APP_BUILD:-1}"

fyne-cross android \
            --debug \
            --arch "$ARCH" \
            --app-id com.gzjjj.memorycalculator \
            --icon Icon.png \
            --keystore "${KEYSTORE:-upload-keystore.jks}" \
            --keystore-pass "$KEYSTORE_PASS" \
            --key-pass "$KEYSTORE_PASS" \
            --key-name "${KEY_ALIAS:-memory-calc-alias}" \
            --name MemoryCalculator \
            --app-version "$APP_VERSION" \
            --app-build "$APP_BUILD" \
            --ldflags "-s -w -X main.appVersion=$APP_VERSION"