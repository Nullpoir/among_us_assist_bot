// Package main は /boot-hiyori をグローバルコマンドとして登録する。
// コマンドの定義を変えたときに、手で 1 回実行する。
// 実行例 (ACCESS_TOKEN を設定して): go -C app run ./cmd/register_commands
// 同じ名前のコマンドがあれば上書きされる。
package main

import (
	"log"

	"among_us_assist_bot/cmd/usecases/boot_handle"
	"among_us_assist_bot/configs"

	"github.com/bwmarrin/discordgo"
)

func main() {
	if configs.BotToken == "" {
		log.Fatal("ACCESS_TOKEN が設定されていません")
	}

	s, err := discordgo.New(configs.DiscordToken)
	if err != nil {
		log.Fatal(err)
	}

	app, err := s.Application("@me")
	if err != nil {
		log.Fatalf("アプリケーション情報の取得に失敗: %v", err)
	}

	cmd, err := s.ApplicationCommandCreate(app.ID, "", boot_handle.Command())
	if err != nil {
		log.Fatalf("コマンドの登録に失敗: %v", err)
	}
	log.Printf("登録しました: /%s (ID %s)", boot_handle.CommandName, cmd.ID)
}
