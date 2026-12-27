#!/bin/bash
# 兼容保留：等价于 ./docker_build.sh arm64。新用法请直接调用 docker_build.sh。
exec "$(dirname "$0")/docker_build.sh" arm64