#!/bin/bash -eu
# ローカル開発 (docker compose) で作ったコンテナ・volume・イメージを消す。
# 対象: 名前に among_us_assist_bot を含むコンテナと volume。名前が among_us_assist_bot で始まるイメージ。
# 該当が 0 件の種類は何もしない。

containers=$(docker ps -a -q --filter "name=among_us_assist_bot")
if [ -n "$containers" ]; then
  # ID ごとに別の引数にするため、引用符で囲まない
  # shellcheck disable=SC2086
  docker rm $containers
fi

volumes=$(docker volume ls -q --filter "name=among_us_assist_bot")
if [ -n "$volumes" ]; then
  # shellcheck disable=SC2086
  docker volume rm $volumes
fi

images=$(docker image ls -q --filter "reference=among_us_assist_bot*")
if [ -n "$images" ]; then
  # shellcheck disable=SC2086
  docker image rm $images
fi
