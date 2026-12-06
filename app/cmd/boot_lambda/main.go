// Package main は /boot-hiyori を受ける起動用 Lambda の入口。
//
// ビルド (Lambda の arm64 向け。ランタイムは provided.al2023、ハンドラは bootstrap):
//
//	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go -C app build -tags lambda.norpc -trimpath -ldflags="-s -w" -o <出力先>/bootstrap ./cmd/boot_lambda
package main

import (
	"context"
	"log"

	"among_us_assist_bot/cmd/usecases/boot_handle"
	"among_us_assist_bot/cmd/utils/ecsservice"
	"among_us_assist_bot/configs"

	"github.com/aws/aws-lambda-go/lambda"
)

func main() {
	pub, err := boot_handle.ParsePublicKey(configs.DiscordPublicKey)
	if err != nil {
		log.Fatalf("DISCORD_PUBLIC_KEY が不正です: %v", err)
	}
	if configs.ECSCluster == "" || configs.ECSService == "" {
		log.Fatal("ECS_CLUSTER と ECS_SERVICE が必要です")
	}
	svc, err := ecsservice.NewFromDefaultConfig(context.Background(), configs.ECSCluster, configs.ECSService)
	if err != nil {
		log.Fatalf("ECS の設定の読み込みに失敗: %v", err)
	}

	h := &boot_handle.Handler{PublicKey: pub, Service: svc}
	lambda.Start(h.Handle)
}
