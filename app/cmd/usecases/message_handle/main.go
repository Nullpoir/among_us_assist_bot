package message_handle

import (
	"log"
	"strconv"
	"strings"
	"sync"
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

// AnswerReceiver は操作 ch の y / n を受け取る。autostop.Monitor が満たす。
// このパッケージは autostop を import しない。
type AnswerReceiver interface {
	Answer(channelID string, yes bool)
}

// answerReceiver は y / n の渡し先。main が dg.Open の前に 1 回だけ書き、ハンドラは読むだけ。
var answerReceiver AnswerReceiver

// SetAnswerReceiver は y / n の渡し先を設定する。nil なら y / n を無視する。
func SetAnswerReceiver(r AnswerReceiver) {
	answerReceiver = r
}

// MessageHandle は操作チャンネルからのコマンドを受信する。
// discordgo は関数の型で登録先のイベントを決めるため、シグネチャを変えない。
func MessageHandle(s *discordgo.Session, m *discordgo.MessageCreate) {
	handleMessage(utils.NewSessionClient(s), m)
}

// handleAnswer は本文が y か n なら渡し先に回す。大文字・小文字は区別しない。それ以外は何もしない。
func handleAnswer(body, channelID string) {
	if answerReceiver == nil {
		return
	}
	switch {
	case strings.EqualFold(body, "y"):
		answerReceiver.Answer(channelID, true)
	case strings.EqualFold(body, "n"):
		answerReceiver.Answer(channelID, false)
	}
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

	body := strings.TrimSpace(m.Content)
	if body != "m" {
		// y / n は自動停止の確認への応答。排他のロックは取らない
		handleAnswer(body, m.ChannelID)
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

	// 現在のミュート状態を確認する。チャンネルは 1 回だけ取得し、上書きの設定にも使う
	meetingCh, err := c.Channel(meetingChID)
	if err != nil {
		log.Printf("ミュート状態の確認失敗: %v", err)
		reply(c, m.ChannelID, "システムエラーです。")
		return
	}

	newMute := !utils.IsChannelSpeakDenied(meetingCh, roleID)

	start := time.Now()
	err = utils.SetChannelSpeakPermission(c, meetingCh, roleID, newMute)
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
	// 管理者のミュートは並行に送り、全員の結果を待ってから応答する
	var wg sync.WaitGroup
	for _, uid := range adminIDs {
		wg.Go(func() {
			if err := c.GuildMemberMute(m.GuildID, uid, newMute); err != nil {
				log.Printf("管理者ミュート失敗 %s: %v", uid, err)
			}
		})
	}
	wg.Wait()

	elapsed := time.Since(start)
	elapsedStr := strconv.FormatFloat(elapsed.Seconds(), 'f', 3, 64) + "s"

	if newMute {
		reply(c, m.ChannelID, "ミュートしました！"+elapsedStr)
	} else {
		reply(c, m.ChannelID, "議論してください！"+elapsedStr)
	}
}
