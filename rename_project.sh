#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

if [[ $# != 1 || ! $1 =~ ^[a-zA-Z0-9._~-]+(/[a-zA-Z0-9._~-]+)*$ ]]; then
    echo "Usage: $0 <module-path>  (example: github.com/myuser/myproject)" >&2
    exit 1
fi
if ! grep -qx 'module go-layout' go.mod; then
    echo 'Expected an unrenamed go-layout template.' >&2
    exit 1
fi

module=$1
# Go 导入和链接器需要完整模块路径，服务名与部署目录只使用项目名。
project=${module##*/}
if [[ $project =~ ^v([2-9]|[1-9][0-9]+)$ && $module == */* ]]; then
    parent=${module%/*}
    project=${parent##*/}
fi
if [[ ! $project =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]]; then
    echo 'Invalid project name.' >&2
    exit 1
fi

# 只修改模板输入，不扫描生成物、Git 元数据、二进制或说明文档。
inplace=(-i)
if [[ $(uname) == Darwin ]]; then
    inplace=(-i '')
fi
go mod edit -module="$module"
find cmd internal -name '*.go' ! -name '*_gen.go' -type f -exec sed "${inplace[@]}" "s|\"go-layout/|\"$module/|g" {} +
sed "${inplace[@]}" "s|go-layout/|$module/|g" buf.gen.yaml makefile
sed "${inplace[@]}" "s|\"go-layout\"|\"$project\"|g" conf/bootstrap.json run.sh internal/server/grpc_test.go
if [[ -f '.run/go build app.run.xml' ]]; then
    sed "${inplace[@]}" -e "s|module name=\"go-layout\"|module name=\"$project\"|" \
        -e "s|package value=\"go-layout\"|package value=\"$module\"|" '.run/go build app.run.xml'
fi

echo "Renamed to $module. Run 'make build' followed by 'make test'."
