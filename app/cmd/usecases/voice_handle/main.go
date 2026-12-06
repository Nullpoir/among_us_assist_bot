package voice_handle

import (
	"log"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/configs"

	"github.com/bwmarrin/discordgo"
)

// VoiceHandle はVC移動イベントを処理する
// 通常ユーザーはチャンネルパーミッションで自動適用されるが、
// 管理者はパーミッションオーバーライドを無視するため個別にGuildMemberMuteする
// discordgo は関数の型で登録先のイベントを決めるため、シグネチャを変えない。
func VoiceHandle(s *discordgo.Session, v *discordgo.VoiceStateUpdate) {
	handleVoice(utils.NewSessionClient(s), v)
}

// handleVoice は VC 移動の本体。Discord 操作は DiscordClient 経由で行う。
func handleVoice(c utils.DiscordClient, v *discordgo.VoiceStateUpdate) {
	if v.BeforeUpdate == nil {
		return
	}

	// VC からの退出は、移動先が無いため何もせずに終える
	if v.ChannelID == "" {
		return
	}

	isAdmin, err := utils.IsUserAdmin(c, v.GuildID, v.UserID)
	if err != nil {
		log.Printf("管理者判定の失敗 %s: %v", v.UserID, err)
		return
	}
	if !isAdmin {
		return
	}

	// 管理者の移動は m と同じサーバーごとのロックの中で行い、m の処理と直列にする
	unlock := utils.LockGuild(v.GuildID)
	defer unlock()

	from, err := utils.ChannelNameFromID(c, v.BeforeUpdate.ChannelID)
	if err != nil {
		log.Printf("移動元のチャンネル名の取得失敗: %v", err)
		return
	}
	to, err := utils.ChannelNameFromID(c, v.ChannelID)
	if err != nil {
		log.Printf("移動先のチャンネル名の取得失敗: %v", err)
		return
	}

	if from == to {
		return
	}

	// Lobby→Meeting: ミュート状態が有効なら管理者を個別ミュート
	if from == configs.LobbyVC && to == configs.MeetingVC {
		meetingChID, err := utils.ChannelIDFromName(c, v.GuildID, configs.MeetingVC)
		if err != nil {
			log.Printf("会議VCの取得失敗: %v", err)
			return
		}
		roleID, err := utils.RoleIDFromName(c, v.GuildID, configs.MuteRole)
		if err != nil {
			log.Printf("ロールの取得失敗: %v", err)
			return
		}
		meetingCh, err := c.Channel(meetingChID)
		if err != nil {
			log.Printf("ミュート状態の確認失敗: %v", err)
			return
		}
		if utils.IsChannelSpeakDenied(meetingCh, roleID) {
			if err := c.GuildMemberMute(v.GuildID, v.UserID, true); err != nil {
				log.Printf("管理者ミュート失敗 %s: %v", v.UserID, err)
			}
		}
	}

	// Meeting→Lobby: 管理者のサーバーミュートを解除
	if from == configs.MeetingVC && to == configs.LobbyVC {
		if err := c.GuildMemberMute(v.GuildID, v.UserID, false); err != nil {
			log.Printf("管理者ミュート解除失敗 %s: %v", v.UserID, err)
		}
	}
}
