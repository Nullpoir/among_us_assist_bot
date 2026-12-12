# 環境づくりとデプロイ

本資料は、本番の構成 (AWS 東京の ECS Fargate と Lambda) と、その作り方・デプロイ手順を扱う。
コマンドはこの資料を正とする。`<...>` は利用者が置き換える。
日々の起動・停止・ログ・費用の確認は、運用手順書 (`docs/operations.md`) を参照する。

## 1. 構成と費用

### 1.1 作るもの

| ファイル | 作るもの |
|---|---|
| `terraform/network.tf` | VPC、公開サブネット 2 つ、インターネットゲートウェイ、送信だけのセキュリティグループ |
| `terraform/iam.tf` | 実行時のロール 4 つ |
| `terraform/ecs.tf` | ECS のクラスター、タスク定義、サービス (desiredCount 0)、ロググループ |
| `terraform/lambda.tf` | 起動用 Lambda、Function URL、ロググループ |
| `terraform/scheduler.tf` | 毎日 5:00 (日本時間) に desiredCount を 0 にするスケジュール |
| `terraform/budgets.tf` | 月の費用が予算の 100% に達したときの通知 |

NAT とロードバランサーは置かない。

### 1.2 費用の目安

| 状態 | 費用 (1) |
|---|---|
| 停止中 | ≒ 0 円 |
| 稼働中 1 時間 | ≒ 3 円 |
| 月 6 時間稼働 | ≒ 18 円 |
| 止め忘れた 1 日 | ≒ 73 円 (2) |

(1) Fargate と公開 IPv4 の料金表による見込み。
(2) 毎日 5:00 の停止により、止め忘れても 1 日分に収まる。

### 1.3 安全網

- 毎日 5:00 (日本時間) に、EventBridge Scheduler が desiredCount を 0 にする。
- 月の費用が予算の 100% に達すると、`BUDGET_EMAIL` に通知が届く。
  - 予算は 3.33 USD。月 500 円を 1 ドル 150 円で換算した値である。
  - 金額は `terraform/variables.tf` の `budget_limit_usd` の既定値で決まる。workflow は渡さない。
  - 変えるときは既定値を直して apply する。
  - 判定はアカウント全体の費用で行う。同じアカウントのほかの費用も含むため、bot が止まっていても通知が届くことがある。
- 起動用 Lambda の同時実行は 2 件に予約する。Function URL に大量の要求が来ても、実行とログの量はこの上限で止まる。
- 起動用 Lambda は、署名の時刻が前後 5 分を超えた要求を拒否する。

### 1.4 残るリスク

- デプロイ用ロールはタスクを起動できるため、起動したタスクから SSM のトークンを読める。1 人で運用し、このロールは main と同じリポジトリの PR からしか引き受けられないので、この状態を受け入れている。

## 2. 最初の準備

1. リポジトリ直下で `tfenv install` を実行する。
2. `terraform version` が `Terraform v1.17.3` を返すことを確かめる。
3. AWS の認証に使うプロファイルを決める。

   ```bash
   aws configure list-profiles
   ```

   使うアカウントのプロファイル名を選ぶ。SSO (シングルサインオン) のプロファイルがまだ無ければ `aws configure sso` で作る。

4. 選んだプロファイルをシェルに設定し、アカウントを確かめる。この手順は省かない。

   ```bash
   export AWS_PROFILE=<プロファイル名>
   aws sts get-caller-identity
   ```

   SSO のプロファイルでログインが切れていれば、`aws sso login` を実行してから `aws sts get-caller-identity` をやり直す。
   使うアカウントの情報が返ることを確かめる。以降の 2 章・3 章・6 章は、この `AWS_PROFILE` を設定したシェルで続けて実行する。

5. bootstrap の provider を取得する。

   ```bash
   terraform -chdir=terraform/bootstrap init
   ```

6. GitHub の OIDC (OpenID Connect) プロバイダが既にあるかを確かめる。

   ```bash
   aws iam list-open-id-connect-providers
   ```

   URL が `token.actions.githubusercontent.com` のプロバイダが既にある場合は、plan の前に、その ARN を取り込む。

   ```bash
   terraform -chdir=terraform/bootstrap import aws_iam_openid_connect_provider.github <ARN>
   ```

7. bootstrap の plan を確かめてから apply する。

   ```bash
   terraform -chdir=terraform/bootstrap plan -out=bootstrap.tfplan
   terraform -chdir=terraform/bootstrap apply bootstrap.tfplan
   terraform -chdir=terraform/bootstrap output
   ```

8. state の写しを S3 に置く。bootstrap の state は手元のファイルのため、写しを残す。

   ```bash
   aws s3 cp terraform/bootstrap/terraform.tfstate s3://<state_bucket>/bootstrap/terraform.tfstate
   ```

`<state_bucket>` は `output` の `state_bucket` の値である。

### 2.1 bootstrap を変えるとき

手元に `terraform/bootstrap/terraform.tfstate` が無ければ、先に S3 の写しを戻す。
戻さずに apply すると、既にあるバケットとロールを作り直そうとして失敗する。

```bash
aws s3 cp s3://<state_bucket>/bootstrap/terraform.tfstate terraform/bootstrap/terraform.tfstate
```

`<state_bucket>` は `among-us-bot-tfstate-<アカウント ID>` である。
その後、2 章の 5・7・8 の順に実行し、apply の後に写しを置き直す。

## 3. ACCESS_TOKEN の登録

bot のトークンは SSM (AWS Systems Manager) のパラメータストアの SecureString に置く。
Terraform の state と Git には書かない。

```bash
read -rs ACCESS_TOKEN_VALUE
aws ssm put-parameter --region ap-northeast-1 --name /among-us-bot/access-token --type SecureString --value "$ACCESS_TOKEN_VALUE"
unset ACCESS_TOKEN_VALUE
```

トークンを替えるときは、次の手順で行う。

1. bot を止める。

   ```bash
   aws ecs update-service --region ap-northeast-1 --cluster among-us-bot --service among-us-bot --desired-count 0
   ```

2. 次の 3 行を実行する。`aws ssm put-parameter` には `--overwrite` を足す。

   ```bash
   read -rs ACCESS_TOKEN_VALUE
   aws ssm put-parameter --region ap-northeast-1 --name /among-us-bot/access-token --type SecureString --value "$ACCESS_TOKEN_VALUE" --overwrite
   unset ACCESS_TOKEN_VALUE
   ```

3. `/boot-hiyori` で起動し直す。

## 4. GitHub の設定

Settings → Secrets and variables → Actions で設定する。値はこの資料に書かない。

| 名前 | 種類 | 中身 |
|---|---|---|
| `AWS_DEPLOY_ROLE_ARN` | Variables | bootstrap の出力 `deploy_role_arn` |
| `TF_STATE_BUCKET` | Variables | bootstrap の出力 `state_bucket` |
| `DISCORD_PUBLIC_KEY` | Variables | Developer Portal の General Information の Public Key |
| `BUDGET_EMAIL` | Secrets | 予算の通知を送るメールアドレス |

Variables の値は Actions のログに出る。秘密の値は Secrets に置く。

チャンネル名・VC 名・ロール名 (`CONTROL_TEXT_CH`・`LOBBY_VC`・`MEETING_VC`・`MUTE_ROLE`) は秘密ではないため、`terraform/variables.tf` の既定値に書く。
名前を変えるときは、既定値を直して main にマージする。

## 5. デプロイの流れ

- PR を作ると、検査の `Actions / Lint` と `Terraform / Lint` が動く。両方が通ると `Terraform / Plan` が動く。plan の結果は Actions のログで確かめる。
- main に push すると、検査 2 つと `Docker / Push` が並行に動く。すべて通ると `Terraform / Apply` が動く。
- 画面の Actions から `workflow_dispatch` で、main の `Terraform / Apply` を流し直せる。
- 対象は `app/**`、`terraform/**`、`.terraform-version`、`.github/workflows/deploy.yml` の変更である。資料だけの変更では動かない。

bot の起動中に、上の対象の変更が main に入ると、bot が入れ替わる (1)。
PR の plan では、イメージのタグが PR ごとに変わるため、タスク定義が毎回作り直しになる (2)。

(1) ECS が旧タスクを止めてから、新しいタスクを起動する。その間は `m` と VC 移動を処理しない。詳細は機能概要 5 章の注 (4) を参照する。
(2) 変更はタスク定義の差分として表示される。

## 6. 最初の apply の後

1. GHCR (GitHub Container Registry) のパッケージを Public にする。最初の push の後、パッケージ設定の Danger Zone で行う。
   初期は Private である。Public は Private に戻せない。
2. Function URL を確かめる。

   ```bash
   aws lambda get-function-url-config --region ap-northeast-1 --function-name among-us-bot-boot --query FunctionUrl --output text
   ```

3. Developer Portal の General Information の Interactions Endpoint URL に、2 の URL を入れて保存する。
4. Discord のコマンドを登録する。登録のトークンは一時的に環境変数で渡し、すぐに消す。

   ```bash
   read -rs ACCESS_TOKEN
   export ACCESS_TOKEN
   go -C app run ./cmd/register_commands
   unset ACCESS_TOKEN
   ```

## 7. 動作の確認

| # | 確かめること | 方法 |
|---|---|---|
| V1 | サービスが desiredCount 0 でできた | 下の `describe-services` の desired・running・pending を見る |
| V2 | Interactions Endpoint を保存できる | Developer Portal で保存する。失敗なら Lambda のログを見る |
| V3 | `/boot-hiyori` に「起動します。」が返る | Discord で実行し、1 分ほどで running が 1 になるのを見る (下の `describe-services`) |
| V4 | 再度の `/boot-hiyori` が「起動済みです。」を返し、`m` が動く | Discord で確かめる。下の `aws logs tail` でログを見る |
| V5 | 0 にした直後に起動したとき、旧タスクが止まる | `update-service --desired-count 0` の直後に `/boot-hiyori` を実行する (1)。下の `list-tasks` と `describe-services` で見る |
| V6 | 30 分無人で止まる | VC に入らずに起動し、30〜31 分後に通知と desired 0 を見る (下の `describe-services`) |
| V7 | 毎日 5:00 の停止が呼ばれた | 翌朝に CloudTrail で UpdateService を見る (2) |
| V8 | 5 分無応答で止まる | 実環境では確かめない。6 時間を超えて遊んだときにログで見る |

確かめるときのコマンド (リージョンは ap-northeast-1、2 章の `AWS_PROFILE` を設定したシェルで実行する):

```bash
aws ecs describe-services --region ap-northeast-1 --cluster among-us-bot --services among-us-bot --query 'services[0].{desired: desiredCount, running: runningCount, pending: pendingCount}'
```

```bash
aws logs tail /ecs/among-us-bot --region ap-northeast-1 --since 10m
```

```bash
aws ecs list-tasks --region ap-northeast-1 --cluster among-us-bot --desired-status RUNNING
aws ecs describe-services --region ap-northeast-1 --cluster among-us-bot --services among-us-bot --query 'services[0].events[:5]'
```

V5 で bot を止めるコマンド:

```bash
aws ecs update-service --region ap-northeast-1 --cluster among-us-bot --service among-us-bot --desired-count 0 --query 'service.desiredCount'
```

```bash
aws cloudtrail lookup-events --region ap-northeast-1 --lookup-attributes AttributeKey=EventName,AttributeValue=UpdateService
```

(1) `n` は継続確認の待ちの間 (起動の 6 時間後) しか受けない。そのため CLI で 0 にする。
    結果は処理設計書 5.8 に書く。
(2) 呼び出し元が `among-us-bot-scheduler` で、`errorCode` が無いことを確かめる。

## 8. 費用の確認

- apply の翌日と 1 週間後に、Billing コンソールの請求と Budgets の画面を見る。
- `aws ce` は 1 回 0.01 ドルかかるため使わない。
- V3〜V6 の稼働は合計 1 時間ほどで、≒ 3 円の見込みである。
- 起動用 Lambda のロググループの量を見る。署名の失敗が大量に出ていれば、対策を別に考える。

## 9. 失敗したとき

| 症状 | 対処 |
|---|---|
| apply が AccessDenied で止まる | 不足した Action を `terraform/bootstrap/deploy_role.tf` に足す。2.1 の手順で bootstrap を apply し直し、ジョブを再実行する |
| bot・Lambda・5:00 の停止が実行時に AccessDenied になる (1) | `terraform/iam.tf` に足した Action を、`terraform/bootstrap/boundary.tf` にも足す。2.1 の手順で bootstrap を apply し直す |
| 最初のサービス作成でサービスリンクロールのエラー | ジョブを再実行する |
| Endpoint の保存に失敗する | Lambda のログと `DISCORD_PUBLIC_KEY` を確かめる |
| `/boot-hiyori` が表示されない | bot の招待に `applications.commands` が含まれるか確かめる |
| apply が `UnreservedConcurrentExecution` の最小値 10 を理由に止まる | アカウントの同時実行の上限が 10 である (2)。Service Quotas で上限の引き上げを申請し、通った後にジョブを再実行する |

(1) apply は通り、実行したときに初めて失敗する。5:00 の停止の失敗は通知されないため、V7 で確かめる。
(2) 予約しない分を 10 以上残す決まりがあるため、上限が 10 だと予約を 1 件も置けない。上限は次のコマンドの `ConcurrentExecutions` で確かめる。

```bash
aws lambda get-account-settings --region ap-northeast-1 --query AccountLimit
```
