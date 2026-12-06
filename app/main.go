package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"among_us_assist_bot/cmd/usecases/autostop"
	"among_us_assist_bot/cmd/usecases/message_handle"
	"among_us_assist_bot/cmd/usecases/voice_handle"
	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/cmd/utils/ecsservice"
	"among_us_assist_bot/configs"
	"github.com/bwmarrin/discordgo"
)

func main() {
	if configs.BotToken == "" {
		log.Fatal("ACCESS_TOKEN が設定されていません")
	}

	dg, err := discordgo.New(configs.DiscordToken)
	if err != nil {
		log.Fatal(err)
	}

	dg.Identify.Intents =
		discordgo.IntentsGuilds |
			discordgo.IntentsGuildMessages |
			discordgo.IntentsGuildVoiceStates |
			discordgo.IntentsMessageContent

	dg.AddHandler(message_handle.MessageHandle)
	dg.AddHandler(voice_handle.VoiceHandle)

	// 自動停止は ECS の設定が両方ある場合だけ有効にする。手元の開発では空のまま無効になる
	var mon *autostop.Monitor
	switch {
	case configs.ECSCluster != "" && configs.ECSService != "":
		svc, err := ecsservice.NewFromDefaultConfig(context.Background(), configs.ECSCluster, configs.ECSService)
		if err != nil {
			log.Fatalf("ECS の設定の読み込みに失敗: %v", err)
		}
		mon = autostop.New(autostop.Config{
			Discord: utils.NewSessionClient(dg),
			Stopper: svc,
			Clock:   autostop.SystemClock{},
		})
		// nil のポインタを interface に入れないため、有効なときだけ渡す
		message_handle.SetAnswerReceiver(mon)
		log.Printf("自動停止を有効にしました (クラスター %s、サービス %s)", configs.ECSCluster, configs.ECSService)
	case configs.ECSCluster == "" && configs.ECSService == "":
		log.Println("ECS_CLUSTER と ECS_SERVICE が未設定のため、自動停止は無効です")
	default:
		log.Println("ECS_CLUSTER と ECS_SERVICE の片方だけが設定されています。自動停止は無効です")
	}

	if err := dg.Open(); err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := dg.Close(); err != nil {
			log.Printf("セッションの切断失敗: %v", err)
		}
	}()

	// 判定は接続の後に始める。SIGTERM のときは判定を止めてから、defer で切断する
	var cancel context.CancelFunc
	var ticker *time.Ticker
	var done chan struct{}
	if mon != nil {
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		ticker = time.NewTicker(autostop.TickInterval)
		done = make(chan struct{})
		go func() {
			defer close(done)
			mon.Run(ctx, ticker.C)
		}()
	}

	log.Println("Bot is running")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	if mon != nil {
		cancel()
		ticker.Stop()
		<-done
	}
}
