#!/bin/bash
# 兼容保留：等价于 ./build.sh arm64。新用法请直接调用 build.sh（支持架构/版本参数）。
exec "$(dirname "$0")/build.sh" arm64