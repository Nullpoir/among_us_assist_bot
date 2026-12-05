package message_handle

import (
	"log"
	"strconv"
	"strings"
	"time"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/configs"

	"github.com/bwmarrin/discordgo"
)

// reply は操作 ch に応答を送る。送れなかったときはログに出す。
func reply(c utils.DiscordClient, channelID, content string) {
	if err := c.ChannelMessageSend(channelID, content); err != nil {
		log.Printf("応答の送信失敗 (ch %s): %v", channelID, err)
	}
}

// MessageHandle は操作チャンネルからのコマンドを受信する。
// discordgo は関数の型で登録先のイベントを決めるため、シグネチャを変えない。
func MessageHandle(s *discordgo.Session, m *discordgo.MessageCreate) {
	handleMessage(utils.NewSessionClient(s), m)
}

// handleMessage は m の本体。Discord 操作は DiscordClient 経由で行う。
func handleMessage(c utils.DiscordClient, m *discordgo.MessageCreate) {
	if m.Author.Bot {
		return
	}

	chName, err := utils.ChannelNameFromID(c, m.ChannelID)
	if err != nil {
		log.Printf("チャンネル名の取得失敗: %v", err)
		reply(c, m.ChannelID, "システムエラーです。")
		return
	}

	if chName != configs.ControlTextChannel {
		return
	}

	if strings.TrimSpace(m.Content) != "m" {
		return
	}

	unlock := utils.LockGuild(m.GuildID)
	defer unlock()

	// 会議VCのチャンネルIDを取得
	meetingChID, err := utils.ChannelIDFromName(c, m.GuildID, configs.MeetingVC)
	if err != nil {
		log.Printf("会議VCの取得失敗: %v", err)
		reply(c, m.ChannelID, "会議VCが見つかりません。")
		return
	}

	// ミュート対象ロールのIDを取得
	roleID, err := utils.RoleIDFromName(c, m.GuildID, configs.MuteRole)
	if err != nil {
		log.Printf("ロールの取得失敗: %v", err)
		reply(c, m.ChannelID, "ミュート対象ロールが見つかりません。")
		return
	}

	// 現在のミュート状態を確認
	isMuted, err := utils.IsChannelSpeakDenied(c, meetingChID, roleID)
	if err != nil {
		log.Printf("ミュート状態の確認失敗: %v", err)
		reply(c, m.ChannelID, "システムエラーです。")
		return
	}

	newMute := !isMuted

	start := time.Now()
	err = utils.SetChannelSpeakPermission(c, meetingChID, roleID, newMute)
	if err != nil {
		log.Printf("パーミッション変更失敗: %v", err)
		reply(c, m.ChannelID, "ミュート操作に失敗しました。")
		return
	}

	// 管理者はパーミッションオーバーライドを無視するため個別にミュート
	adminIDs, err := utils.GetAdminUserIDsInVoiceChannel(c, m.GuildID, configs.MeetingVC)
	if err != nil {
		log.Printf("管理者の列挙で失敗: %v", err)
	}
	for _, uid := range adminIDs {
		if err := c.GuildMemberMute(m.GuildID, uid, newMute); err != nil {
			log.Printf("管理者ミュート失敗 %s: %v", uid, err)
		}
	}

	elapsed := time.Since(start)
	elapsedStr := strconv.FormatFloat(elapsed.Seconds(), 'f', 3, 64) + "s"

	if newMute {
		reply(c, m.ChannelID, "ミュートしました！"+elapsedStr)
	} else {
		reply(c, m.ChannelID, "議論してください！"+elapsedStr)
	}
}
