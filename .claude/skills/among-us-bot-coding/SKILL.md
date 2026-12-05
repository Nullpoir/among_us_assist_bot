---
name: among-us-bot-coding
description: Among Us 進行補助 bot の Go コード (app/ 配下) を書く・直すとき、discordgo や Discord API の使い方を調べるときに読む。公式資料 (Effective Go、Go Code Review Comments、discordgo、Discord API リファレンス) を根拠にする手順と、ハイブリッドミュート・必要権限・ステートレス・ハンドラの並行実行などの不変条件を定める。「実装して」「修正して」「ハンドラを足して」などの指示で参照する。
---

# among-us-bot-coding (Go コード作成のルール)

この bot の Go コードを書くときの根拠の取り方と、壊してはいけない不変条件を定める。

## 1. 根拠にする資料

| 対象 | 参照先 | 使う場面 |
|---|---|---|
| Go の書き方 | `https://go.dev/doc/effective_go` と `https://go.dev/wiki/CodeReviewComments` | 命名、エラー処理、goroutine |
| discordgo v0.29.0 | `https://pkg.go.dev/github.com/bwmarrin/discordgo@v0.29.0` と手元のソース (1) | 関数の挙動と既定値 |
| Discord API | `https://discord.com/developers/docs/reference` | エンドポイント、権限、レート制限 |
| この bot の振る舞い | `docs/design/functional-overview.md` と `docs/design/process-design.md` | 現在の挙動とエラー時の応答 |

(1) 手元のソースは `go env GOMODCACHE` が示すディレクトリの下の `github.com/bwmarrin/discordgo@v0.29.0/` にある。

- 公式資料を根拠に書く。レビューも同じ基準を使う。
- API とライブラリの挙動を推測で書かない。上の参照先で確かめてから書く。
- 確かめられなかったときは、確かめられなかった事実を PR の説明か報告に書く。
- discordgo のバージョンは `app/go.mod` で確かめる。別バージョンの資料を根拠にしない。
- 次のときは、実装前に利用者に判断を仰ぐ。
  - 公式資料に用途の記載が無い
  - 公式資料どうしが食い違う
  - 構成 (パッケージ分割やミュート方式) を変える必要がある

## 2. 振る舞いの正

- 振る舞いの正は `docs/design/` の 2 本 (機能概要の `functional-overview.md` と処理設計書の `process-design.md`) である。
- `.claude/CLAUDE.md` と食い違うときは `docs/design/` を正とする。
- 振る舞いを変えたら、同じ変更で 2 本を直す。

## 3. 不変条件

| # | 不変条件 | 根拠 |
|---|---|---|
| 1 | 通常プレイヤーは、会議 VC の権限の上書きで `MUTE_ROLE` の `SPEAK` を拒否して切り替える。ユーザー単位の `GuildMemberMute` に戻さない | process-design.md 5.1 |
| 2 | 管理者 (`ADMINISTRATOR` を持つ人とサーバーオーナー) は上書きを無視する。管理者だけ `GuildMemberMute` で補う | process-design.md 5.1、3.1 |
| 3 | 会議 VC の人数に比例する Discord への REST 呼び出しを増やさない | process-design.md 3.2 |
| 4 | ミュート状態の正は、会議 VC の上書きの `SPEAK` 拒否ビット。bot のメモリや外部ストアに複製しない | process-design.md 4 章 |
| 5 | 権限の上書きは、既存の許可・拒否を読んでから `SPEAK` のビットだけを変える | process-design.md 3.1 の (1) |
| 6 | 必要権限は functional-overview.md 3.2 が正。上書きで許可・拒否できる権限の制約も同じ節の注記にある | functional-overview.md 3.2 の (1) |
| 7 | 対象サーバーはイベントの `GuildID` で決める。ch とロールは環境変数の名前と完全一致で解決する | process-design.md 4 章、5.2 |
| 8 | 環境変数を読むのは `app/configs/` だけ | process-design.md 1.2 |

- Discord の呼び出しを足して権限が増えたら、`functional-overview.md` 3.2 を同じ変更で直す。

## 4. Go の書き方

- ハンドラは並行に走る前提で書く。
  - discordgo v0.29.0 は `Session.SyncEvents` が既定 `false` で、ハンドラを 1 件ごとに goroutine で起動する (`event.go` の `handle`)。
  - `app/main.go` は `SyncEvents` を設定していない。`MessageHandle` と `VoiceHandle` は並行に走りうる。
  - ハンドラから書き換えるパッケージ変数や map には、排他 (`sync.Mutex` など) を入れる。
  - Discord の状態を読み、反転して書き戻す処理は、並行に走ると結果が食い違う。
  - discordgo のバージョンを上げたら、この既定値を確かめ直す。
- エラーを捨てない。`_` で受ける形も、戻り値を受けずに呼ぶ形も避ける。
- 失敗と正常な結果 (0 件や `false`) を、同じ戻り値で返さない。
- goroutine を起動したら、終わる条件をコードで示す (Go Code Review Comments の「Goroutine Lifetimes」)。
- 変更したファイルは `gofmt -w <ファイル>` で整形する。
- コメント・ログ・利用者向けの文言は日本語で書く。識別子とファイル名は英語にする。
- module path は `among_us_assist_bot` のまま変えない。Go のソースは `app/` の下に置く。
- Discord の操作は `utils.DiscordClient` を通して呼ぶ。
  - `app/cmd/usecases` と `app/cmd/utils` では、`*discordgo.Session` を入口で `utils.NewSessionClient` に渡す以外に使わない (`s.State` を含む)。セッションの作成・Intents の設定・ハンドラの登録・接続と切断は `app/main.go` で行う。例外は `utils.SessionClient` (本番の実装) だけである。
  - キャッシュは `DiscordClient` の `CachedGuild`・`CachedChannel` で読む。`State.Guild` などを直接呼ばない。
  - `AddHandler` に渡す入口の関数は、`utils.NewSessionClient` で実装を作って本体を呼ぶだけにする。discordgo は関数のシグネチャで登録先のイベントを決めるため、入口のシグネチャは変えない。
  - `DiscordClient` にメソッドを足したら、`app/cmd/utils/discordtest` の `Fake` にも足す。
- テストは標準の `testing` だけで書き、Discord 操作は `discordtest.Fake` で差し替える。

## 5. 書き終えたら確かめること

- リポジトリのルートで次の 4 つを実行し、すべて成功させる。
  - `go -C app build ./...`
  - `go -C app vet ./...`
  - `go -C app test ./...`
  - `go -C app test -race ./...`
- `app` を作業ディレクトリにして `golangci-lint run ./...` を実行し、指摘を 0 件にする。CI の lint ジョブと同じ確認である。
  - golangci-lint は、CI (`.github/workflows/ci.yml`) の lint ジョブが `version` に固定している版を使う。
  - 入れ方は `https://golangci-lint.run/docs/welcome/install/` にある。
  - 設定は `app/.golangci.yml` にある。既定の 5 つの Lint に加え、gofmt の未整形も指摘する。
  - gofmt の確認は `gofmt -s` 相当で、`gofmt -w` では直らない簡略化も指摘する。未整形の指摘は、同じ作業ディレクトリで `golangci-lint fmt ./...` を実行して直す。
  - リポジトリのルートで実行すると、module が見つからず型検査に失敗する。`0 issues.` と出ても終了コードは 7 で、確認になっていない。
- 3 章の不変条件を 1 行ずつ見直す。
- 振る舞いを変えたなら、`docs/design/` の 2 本を直したか確かめる。
- レビューは `.claude/skills/among-us-bot-review/SKILL.md` の手順で行う。

## 6. PMO plugin を使う場合

PMO plugin が入っている環境では、実装を `/pmo:workflow code-safe` から始める。
