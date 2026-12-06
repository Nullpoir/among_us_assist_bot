# ブランチとコミットの運用

作業は `main` から短いブランチを切り、`main` に PR を出して squash でマージする。`main` は本番に出すコードである。

## ブランチ

| ブランチ | 役割 | 誰が更新するか |
|---|---|---|
| `main` | 本番に出すコード。GitHub の既定ブランチ | 作業ブランチの PR (squash) |
| 作業ブランチ | 1 つの変更。`main` から切る | 各自 |

### 作業ブランチの名前

`<種類>/<内容>` にする。内容は英小文字とアンダースコアで書く (例: `feat/mute_toggle`)。

| 種類 | 使うとき |
|---|---|
| `feat/` | bot の機能 |
| `fix/` | 不具合の修正 |
| `docs/` | `docs/` の資料 |
| `infra/` | CI・Dockerfile・デプロイ・ローカル環境 |
| `chore/` | 依存の更新・設定・Claude Code の SKILL など |

## PR とマージ

| PR | マージの方法 | 理由 |
|---|---|---|
| 作業ブランチ → `main` | **squash** | `main` の履歴を 1 PR = 1 コミットにする |
| 作業ブランチ → `main` (コミットを分けて残したいとき) | rebase | 整形だけのコミットなど、ほかの変更と混ぜたくないコミットを残す。各コミットが単体で CI を通る状態にしておく |

- PR の本文は `.github/pull_request_template.md` に沿って書く
- マージの条件: 動いたチェックがすべて通っていること
  - `app/` か `.github/workflows/ci.yml` を変えた PR は、`Code CI / Go / Lint` と `Code CI / Go / Test`
  - Deploy が動いた PR は、`Deploy / Actions / Lint`・`Deploy / Terraform / Lint`・`Deploy / Terraform / Plan`
  - `docs/` を変えた PR は、`Docs CI / Markdown / Lint`
- 1 つの PR は 1 つの目的にする

## コミットメッセージ

- squash では PR のタイトルがコミットメッセージになる。PR のタイトルを、次の書き方で書く
- 日本語の 1 文で「何をどうする」を書く。`feat:` などの接頭辞は付けない (例: 「管理者の VC 移動を `m` と同じ排他に入れる」)
- 整形だけ・設定だけなど、コードの振る舞いを変えないときは括弧で添える (例: 「gofmt で整形する(コードの変更なし)」)
- rebase で残すコミットも同じ書き方にする
