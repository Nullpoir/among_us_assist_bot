#!/usr/bin/env bash
# 起動用 Lambda のデプロイ用 zip を作る。同じコードからは同じバイト列の zip ができる。
# 使い方: bash app/build/build_boot_lambda.sh <出力する zip の絶対パス>
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "使い方: $0 <出力する zip の絶対パス>" >&2
  exit 1
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

# 出力先の親を作り、絶対パスに直す。後で作業ディレクトリを移すため。
mkdir -p "$(dirname "$1")"
out="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# フラグは app/cmd/boot_lambda/main.go の先頭コメントと同じ。-buildvcs=false だけを足す。
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go -C "$repo_root/app" build -tags lambda.norpc -trimpath -buildvcs=false -ldflags="-s -w" \
  -o "$tmp/bootstrap" ./cmd/boot_lambda

# 実行権と更新日時を固定し、zip にも同じ値を入れる。
chmod 0755 "$tmp/bootstrap"
TZ=UTC touch -t 202001010000 "$tmp/bootstrap"

rm -f "$out"
cd "$tmp"
TZ=UTC zip -X -q "$out" bootstrap
