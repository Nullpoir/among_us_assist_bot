# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project概要

Among Us進行補助bot — Go言語で書かれたDiscordボット。Among Usゲームのボイスチャンネルミュート管理を自動化します。ミーティングボイスチャンネル内のプレイヤーのミュートを一括切り替えし、ロビーとミーティングボイスチャンネル間を移動するプレイヤーを自動ミュート/ミュート解除します。

## 開発コマンド

### ローカル
```bash
docker-compose up          # starts bot
docker-compose up --build  # rebuild and start
```

[Air](https://github.com/air-verse/air) によるHotReload環境を作っています。

### docs/ の Markdown の lint

`Docs CI / Markdown / Lint` と同じ検査を手元で流す。Node の版は `.node-version` (anyenv の nodenv が読む) で決まる。設定は `.markdownlint-cli2.jsonc` にある。

```bash
npx --yes markdownlint-cli2@0.24.2 "docs/**/*.md"
```

## 環境変数

```
cp .env.example .env
```
その後変数を埋めて下さい

| 変数 | 目的 |
|---|---|
| `ACCESS_TOKEN` | Discord bot token |
| `CONTROL_TEXT_CH` | mを受け入れるch名 |
| `LOBBY_VC` | ロビーVC名 |
| `MEETING_VC` | 会議VC名 |
| `MUTE_ROLE` | ミュート対象ロール名（チャンネルパーミッション制御用） |
| `ECS_CLUSTER` | 自動停止で操作する ECS のクラスター名。手元では空 |
| `ECS_SERVICE` | 自動停止で操作する ECS のサービス名。手元では空 |

本番の値の置き場は `docs/deploy.md` の 3・4 章を参照ください。

## 構成

```
app/
├── main.go                           # Entry point: creates Discord session, registers handlers
├── configs/environment.go            # Global config loaded from env vars at init
├── cmd/
│   ├── boot_lambda/main.go           # Lambda entry point for /boot-hiyori
│   ├── register_commands/main.go     # Registers the /boot-hiyori command (run by hand)
│   ├── usecases/
│   │   ├── autostop/                 # Auto stop: 6-hourly continue check, empty-VC timer, desiredCount 0
│   │   ├── boot_handle/              # Lambda handler: signature check, /boot-hiyori → desiredCount 1
│   │   ├── message_handle/main.go    # Handles "m" command → bulk mute toggle
│   │   └── voice_handle/main.go      # Handles VC move events → auto mute/unmute
│   └── utils/
│       ├── discord_utils.go          # Shared Discord API helpers
│       └── ecsservice/               # ECS desiredCount read/write
└── build/
    ├── Dockerfile                    # Production image: multi-stage (golang:1.27 build → alpine runtime, non-root)
    ├── Dockerfile.dev                # Dev image with Air hot-reload
    └── build_boot_lambda.sh          # Builds the deterministic Lambda zip
```

**イベント駆動設計**: `main.go` には以下のイベントハンドラを組み込んでいます:
- `MessageHandle` — `CONTROL_TEXT_CH`で`m`を受け取ったら、`MEETING_VC`のmute/unmuteを切り替えます
- `VoiceHandle` — 管理者がVC間を移動した際に個別ミュート/解除を行います

## デプロイ

- 本番は AWS 東京の ECS Fargate と Lambda で動く
- Terraform は `terraform/` にある (準備用は `terraform/bootstrap/`、版は `.terraform-version`)
- workflow は `.github/workflows/deploy.yml` にある
- 手順は `docs/deploy.md` にある
- 日々の起動・停止・ログ・費用の確認は `docs/operations.md` にある (AWS のプロファイルは `aus-prd`)

## ミュート方式（ハイブリッド）

ユーザー単位のサーバーミュート（`GuildMemberMute`）ではなく、**チャンネルパーミッションオーバーライド**で`MUTE_ROLE`の`SPEAK`権限をdeny/clearする方式。1回のAPIコールでユーザー数に関係なく完了する。

ただし`ADMINISTRATOR`権限を持つユーザーはパーミッションオーバーライドを無視するため、管理者のみ個別に`GuildMemberMute`を実行するハイブリッド方式をとっている。

- Botに必要な権限: `docs/design/functional-overview.md` の「3.2 bot に必要な権限と Intents」を参照ください

## 重要な内容

- 日本語のProjectです
- Go module pathは `among_us_assist_bot`
- `main` がデフォルトブランチです。ブランチ名・PR・コミットメッセージは `docs/branch.md` に従います
- Goソースコードはプロジェクトルート直下の`app`ディレクトリにあります
- 挙動の資料は`docs/design/`にあります: `functional-overview.md`（機能概要）、`process-design.md`（処理設計書）
- Discord API内容を認識ください：https://discord.com/developers/docs/reference

