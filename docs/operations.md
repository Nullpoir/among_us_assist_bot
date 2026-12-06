# 運用手順書

本資料は、本番の bot を日々動かすときのコマンドをまとめる。
環境の作り方とデプロイは `docs/deploy.md` を参照する。
`<...>` は利用者が置き換える。

## 1. 準備

コマンドは、AWS のプロファイル `aus-prd` を設定したシェルで実行する。

```bash
export AWS_PROFILE=aus-prd
```

アカウントを確かめる。この手順は省かない。

```bash
aws sts get-caller-identity
```

- SSO (シングルサインオン) のプロファイルでログインが切れていれば、`aws sso login` を実行してからやり直す。
- 以降のコマンドは、すべてこのシェルで続けて実行する。
- リージョンは東京 (`ap-northeast-1`) で、各コマンドに書いてある。

## 2. 状態を見る

### 2.1 bot が動いているか

```bash
aws ecs describe-services --region ap-northeast-1 --cluster among-us-bot --services among-us-bot --query 'services[0].{desired: desiredCount, running: runningCount, pending: pendingCount}'
```

| 項目 | 意味 |
|---|---|
| `desired` | 動かしたいタスクの数。1 なら起動中、0 なら停止中 |
| `running` | 動いているタスクの数 |
| `pending` | 起動の途中にあるタスクの数 |

起動の直後は `desired` が 1 で `running` が 0 になる。
`/boot-hiyori` から bot の接続まで、45 秒ほどかかる。

### 2.2 起動と停止の履歴

直近 5 件を、新しい順に出す。

```bash
aws ecs describe-services --region ap-northeast-1 --cluster among-us-bot --services among-us-bot --query 'services[0].events[:5].[createdAt,message]' --output text
```

## 3. 起動と停止

### 3.1 起動する

Discord で `/boot-hiyori` を実行する。
Discord が使えないときは、CLI で desiredCount を 1 にする。

```bash
aws ecs update-service --region ap-northeast-1 --cluster among-us-bot --service among-us-bot --desired-count 1 --query 'service.desiredCount'
```

### 3.2 止める

bot は次のときに自動で止まる。
条件と通知の詳細は、機能概要 (`docs/design/functional-overview.md`) の 2.5・2.6 を参照する。

- ロビー VC と会議 VC が 30 分続けて無人になったとき
- 6 時間ごとの継続確認に `n` が返ったか、5 分以内に応答が無いとき
- 毎日 5:00 (日本時間)

すぐに止めたいときは、CLI で desiredCount を 0 にする。

```bash
aws ecs update-service --region ap-northeast-1 --cluster among-us-bot --service among-us-bot --desired-count 0 --query 'service.desiredCount'
```

タスクは 10 秒ほどで止まる。2.1 のコマンドで `running` が 0 になったことを確かめる。

## 4. ログを見る

### 4.1 bot のログ

自動停止の理由と、Discord の操作の失敗はここに出る。

```bash
aws logs tail /ecs/among-us-bot --region ap-northeast-1 --since 10m --format short
```

### 4.2 起動用 Lambda のログ

`/boot-hiyori` が効かないときに見る。

```bash
aws logs tail /aws/lambda/among-us-bot-boot --region ap-northeast-1 --since 10m --format short
```

### 4.3 オプション

| オプション | 使うとき |
|---|---|
| `--since 1h` / `--since 1d` | 遡る期間を延ばす |
| `--follow` | 流れてくるログを見続ける。`Ctrl+C` で抜ける |

## 5. 費用を見る

今月の実績と月末の予測を、予算 `among-us-bot-monthly` から読む。

```bash
aws budgets describe-budget --account-id "$(aws sts get-caller-identity --query Account --output text)" --budget-name among-us-bot-monthly --query 'Budget.{limit: BudgetLimit.Amount, actual: CalculatedSpend.ActualSpend.Amount, forecast: CalculatedSpend.ForecastedSpend.Amount}'
```

- 単位は USD。予算は 3.33 USD (月 500 円) である。
- 値はアカウント全体の費用で、数時間から半日ほど遅れる。
- このコマンドは無料である。サービス別の内訳を出す `aws ce` は 1 回 0.01 USD かかるため、必要なときだけ使う。

## 6. 困ったとき

| 症状 | 見るもの | 対処 |
|---|---|---|
| `/boot-hiyori` が失敗を返す | 4.2 の Lambda のログ | 2.1 で `desired` が 1 なら起動は進んでいる。1 分待って 2.1 を見直す (1) |
| `/boot-hiyori` が表示されない | Discord の bot の招待 | 招待に `applications.commands` が含まれるか確かめる |
| 起動したのに bot が反応しない | 2.1 と 4.1 | `running` が 1 で、4.1 に「Bot is running」が出ているか確かめる |
| `m` で一部の人がミュートされない | その人のロール | 機能概要の 3.3 (ロール構成) を参照する |
| bot が止まらない | 2.1 と 4.1 | 3.2 のコマンドで止める |
| 予算の通知が届いた | 5 の費用 | 2.1 で bot が止まっているか確かめる |

(1) 起動用 Lambda は、ECS の呼び出しが 2 秒を超えると失敗を返す。しばらく呼ばれていなかった後の最初の呼び出しは 2 秒近くかかることがある。

## 7. めったに使わないもの

### 7.1 Interactions Endpoint の URL

Developer Portal に入れ直すときに使う。

```bash
aws lambda get-function-url-config --region ap-northeast-1 --function-name among-us-bot-boot --query FunctionUrl --output text
```

### 7.2 毎日 5:00 の停止が動いたか

desiredCount を変えた記録を、新しい順に 5 件出す。

```bash
aws cloudtrail lookup-events --region ap-northeast-1 --lookup-attributes AttributeKey=EventName,AttributeValue=UpdateService --max-results 5 --query 'Events[].[EventTime,Username]' --output text
```

5:00 ごろの行で、`Username` に `among-us-bot-scheduler` を含む行が 5:00 の停止である。

### 7.3 トークンを替える

`docs/deploy.md` の 3 章を参照する。
