# Among us進行補助bot概要
これはdiscord内で動くAmong usの進行を補助するアプリケーションです。
vc接続時に問題となる一斉mute切り替えについて比較的環境を選ばない形で解決をしています。

## 資料

- [機能概要](docs/design/functional-overview.md): 何ができるツールか、動かすための前提と環境変数
- [処理設計書](docs/design/process-design.md): イベントハンドラの処理フローと共通関数の責務
- [環境づくりとデプロイ](docs/deploy.md): AWS の準備、GitHub と Discord の設定、確認の手順
- [運用手順書](docs/operations.md): 起動・停止、ログと費用の確認、困ったときの対処
