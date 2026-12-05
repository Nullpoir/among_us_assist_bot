package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"among_us_assist_bot/cmd/usecases/message_handle"
	"among_us_assist_bot/cmd/usecases/voice_handle"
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

	if err := dg.Open(); err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := dg.Close(); err != nil {
			log.Printf("セッションの切断失敗: %v", err)
		}
	}()

	log.Println("Bot is running")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
}
