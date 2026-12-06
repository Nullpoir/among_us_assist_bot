package configs

import (
	"os"
)

var (
	BotToken           = os.Getenv("ACCESS_TOKEN")
	DiscordToken       = "Bot " + BotToken
	ControlTextChannel = os.Getenv("CONTROL_TEXT_CH")    // m を受け付ける text ch
	LobbyVC            = os.Getenv("LOBBY_VC")           // 移動元 VC
	MeetingVC          = os.Getenv("MEETING_VC")         // 移動先 VC
	MuteRole           = os.Getenv("MUTE_ROLE")          // ミュート対象ロール名
	ECSCluster         = os.Getenv("ECS_CLUSTER")        // 自動停止と起動で操作する ECS クラスター名
	ECSService         = os.Getenv("ECS_SERVICE")        // 同じく ECS サービス名
	DiscordPublicKey   = os.Getenv("DISCORD_PUBLIC_KEY") // 起動用 Lambda だけが使う。Developer Portal の公開鍵 (16 進)
)
