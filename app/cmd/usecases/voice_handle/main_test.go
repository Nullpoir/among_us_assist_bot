package voice_handle

import (
	"errors"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/cmd/utils/discordtest"
	"among_us_assist_bot/configs"

	"github.com/bwmarrin/discordgo"
)

// テストは configs を共有するため、t.Parallel は使わない。
func TestMain(m *testing.M) {
	configs.ControlTextChannel = discordtest.NameControl
	configs.LobbyVC = discordtest.NameLobby
	configs.MeetingVC = discordtest.NameMeeting
	configs.MuteRole = discordtest.NameMuteRole
	os.Exit(m.Run())
}

// newVoiceUpdate は VC 移動のイベントを作る。hasBefore が false なら移動元の状態を入れない。
func newVoiceUpdate(userID, from, to string, hasBefore bool) *discordgo.VoiceStateUpdate {
	v := &discordgo.VoiceStateUpdate{
		VoiceState: &discordgo.VoiceState{GuildID: discordtest.GuildID, ChannelID: to, UserID: userID},
	}
	if hasBefore {
		v.BeforeUpdate = &discordgo.VoiceState{GuildID: discordtest.GuildID, ChannelID: from, UserID: userID}
	}
	return v
}

func TestHandleVoice(t *testing.T) {
	cases := []struct {
		name        string
		userID      string
		from, to    string
		hasBefore   bool
		muted       bool // 会議 VC に SPEAK 拒否の上書きを置く
		prepare     func(f *discordtest.Fake)
		wantNoCalls bool
		wantMutes   []string
		extra       func(t *testing.T, f *discordtest.Fake) // 補足の確認。nil なら何もしない
	}{
		{name: "V1 移動元の無いイベント", userID: discordtest.UserAdmin, to: discordtest.ChannelMeeting, hasBefore: false, wantNoCalls: true},
		{
			name: "V2 通常のプレイヤーは何もしない", userID: discordtest.UserPlayer1,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
			extra: func(t *testing.T, f *discordtest.Fake) {
				if n := len(f.CallsOf(discordtest.MethodGuildMember)); n != 1 {
					t.Errorf("GuildMember の回数: got %d, want 1", n)
				}
			},
		},
		{
			name: "V3 ロビーから会議へ・ミュート中なら管理者をミュート", userID: discordtest.UserAdmin,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
			wantMutes: []string{"u-admin:true"},
		},
		{
			name: "V4 ロビーから会議へ・発言可能なら何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true,
		},
		{
			name: "V5 会議からロビーへ・状態に関係なく解除する", userID: discordtest.UserAdmin,
			from: discordtest.ChannelMeeting, to: discordtest.ChannelLobby, hasBefore: true,
			wantMutes: []string{"u-admin:false"},
		},
		{
			name: "V6 VC からの退出は何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelMeeting, to: "", hasBefore: true, muted: true,
			wantNoCalls: true,
		},
		{
			name: "V7 同じ VC への移動は何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelMeeting, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
		},
		{
			name: "V8 ロビー以外からの会議への移動は何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelWork, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
		},
		{
			name: "V9 管理者の判定が失敗したら何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodGuildMember, discordtest.UserAdmin, errors.New("boom"))
			},
		},
		{
			name: "V10 会議 VC の状態の取得が失敗したら何もしない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true,
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodChannel, discordtest.ChannelMeeting, errors.New("boom"))
			},
		},
		{
			name: "V11 ミュートが失敗しても panic しない", userID: discordtest.UserAdmin,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodGuildMemberMute, discordtest.UserAdmin, errors.New("boom"))
			},
			wantMutes: []string{"u-admin:true"},
		},
		{
			name: "V12 サーバーオーナーも管理者として扱う", userID: discordtest.UserOwner,
			from: discordtest.ChannelLobby, to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
			wantMutes: []string{"u-owner:true"},
		},
		{
			name: "V13 移動元の名前を引けなければ何もしない", userID: discordtest.UserAdmin,
			from: "c-ghost", to: discordtest.ChannelMeeting, hasBefore: true, muted: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			if tc.muted {
				f.SetOverwrite(discordtest.ChannelMeeting, discordgo.PermissionOverwrite{
					ID:   discordtest.RoleMute,
					Type: discordgo.PermissionOverwriteTypeRole,
					Deny: discordgo.PermissionVoiceSpeak,
				})
			}
			if tc.prepare != nil {
				tc.prepare(f)
			}

			handleVoice(f, newVoiceUpdate(tc.userID, tc.from, tc.to, tc.hasBefore))

			if tc.wantNoCalls {
				if n := len(f.Calls()); n != 0 {
					t.Fatalf("呼び出し回数: got %d, want 0", n)
				}
			}
			if got := f.MuteLog(); !slices.Equal(got, tc.wantMutes) {
				t.Errorf("個別のミュート: got %v, want %v", got, tc.wantMutes)
			}
			// 退出の場合は移動先の取得をしないこと (全ケース共通)
			for _, c := range f.CallsOf(discordtest.MethodChannel) {
				if c.ChannelID == "" {
					t.Errorf("ChannelID が空の Channel 呼び出しがあった")
				}
			}
			if tc.extra != nil {
				tc.extra(t, f)
			}
		})
	}
}

// waitUntil は条件が成り立つまで短い間隔で確かめる。2 秒を過ぎたら失敗にする。
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("待ち時間を過ぎた: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// 管理者の移動は m と同じサーバーごとのロックの中で行う。
// ロックを持っている間はミュートせず、解放後に 1 回だけミュートする。
func TestHandleVoiceWaitsForGuildLock(t *testing.T) {
	f := discordtest.NewFixture(nil, discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting))

	unlock := utils.LockGuild(discordtest.GuildID)
	var once sync.Once
	release := func() { once.Do(unlock) }
	defer release()

	done := make(chan struct{})
	go func() {
		defer close(done)
		handleVoice(f, newVoiceUpdate(discordtest.UserAdmin, discordtest.ChannelMeeting, discordtest.ChannelLobby, true))
	}()

	// 管理者の判定 (CachedGuild の呼び出し) まで進んだことを確かめてから、ロックの間の振る舞いを見る
	waitUntil(t, "管理者の判定", func() bool {
		return len(f.CallsOf(discordtest.MethodCachedGuild)) >= 1
	})
	select {
	case <-done:
		t.Fatal("ロックを持っている間に移動の処理が終わった")
	case <-time.After(100 * time.Millisecond):
	}
	if got := f.MuteLog(); len(got) != 0 {
		t.Fatalf("ロックの間の個別のミュート: got %v, want 空", got)
	}

	release()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ロックを解放したあとも移動の処理が終わらない")
	}
	if got := f.MuteLog(); !slices.Equal(got, []string{"u-admin:false"}) {
		t.Errorf("個別のミュート: got %v, want [u-admin:false]", got)
	}
}

// 通常のプレイヤーの移動は、ロックを持っていても待たずに終わる。
func TestHandleVoiceNonAdminDoesNotWaitForGuildLock(t *testing.T) {
	f := discordtest.NewFixture(nil)

	unlock := utils.LockGuild(discordtest.GuildID)
	defer unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		handleVoice(f, newVoiceUpdate(discordtest.UserPlayer1, discordtest.ChannelLobby, discordtest.ChannelMeeting, true))
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("通常のプレイヤーの移動がロックを待った")
	}
	if got := f.MuteLog(); len(got) != 0 {
		t.Errorf("個別のミュート: got %v, want 空", got)
	}
}
