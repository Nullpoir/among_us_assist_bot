package message_handle

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/cmd/utils/discordtest"
	"among_us_assist_bot/configs"

	"github.com/bwmarrin/discordgo"
)

// テストは configs と utils.LockGuild のロックを共有するため、t.Parallel は使わない。
func TestMain(m *testing.M) {
	configs.ControlTextChannel = discordtest.NameControl
	configs.LobbyVC = discordtest.NameLobby
	configs.MeetingVC = discordtest.NameMeeting
	configs.MuteRole = discordtest.NameMuteRole
	os.Exit(m.Run())
}

const (
	msgMuted   = "ミュートしました！"
	msgRelease = "議論してください！"
)

// newMessage は操作 ch へのメッセージを作る。
func newMessage(channelID, content string, bot bool) *discordgo.MessageCreate {
	return &discordgo.MessageCreate{
		Message: &discordgo.Message{
			ChannelID: channelID,
			GuildID:   discordtest.GuildID,
			Content:   content,
			Author:    &discordgo.User{ID: "u-sender", Bot: bot},
		},
	}
}

// denyOverwrite は会議 VC に置く、SPEAK 拒否のロール上書き。
func denyOverwrite() discordgo.PermissionOverwrite {
	return discordgo.PermissionOverwrite{
		ID:   discordtest.RoleMute,
		Type: discordgo.PermissionOverwriteTypeRole,
		Deny: discordgo.PermissionVoiceSpeak,
	}
}

func TestHandleMessage(t *testing.T) {
	cases := []struct {
		name            string
		mutate          func(g *discordgo.Guild)
		voice           []*discordgo.VoiceState
		prepare         func(f *discordtest.Fake)
		bot             bool
		channelID       string // 空なら ChannelControl
		content         string // 空なら "m"
		wantNoCalls     bool
		wantSets        int // ChannelPermissionSet の回数
		wantDenySpeak   bool
		wantMutes       []string
		wantReplyCh     string // 空なら ChannelControl
		wantReplyPrefix string // 空なら応答は送られない
	}{
		{name: "M1 発言者が bot", bot: true, wantNoCalls: true},
		{name: "M2 操作 ch ではない", channelID: discordtest.ChannelOther, wantSets: 0},
		{name: "M3 m ではない本文", content: "mm", wantSets: 0},
		{name: "M4 ミュートする", content: " m\n", wantSets: 1, wantDenySpeak: true, wantReplyPrefix: msgMuted},
		{
			name: "M5 ch の名前を引けない", channelID: "c-ghost", wantSets: 0,
			wantReplyCh: "c-ghost", wantReplyPrefix: "システムエラーです。",
		},
		{
			name: "M6 会議 VC が無い", mutate: func(g *discordgo.Guild) { discordtest.RemoveChannel(g, discordtest.ChannelMeeting) },
			wantSets: 0, wantReplyPrefix: "会議VCが見つかりません。",
		},
		{
			name: "M7 ミュート対象ロールが無い", mutate: func(g *discordgo.Guild) { discordtest.RemoveRole(g, discordtest.RoleMute) },
			wantSets: 0, wantReplyPrefix: "ミュート対象ロールが見つかりません。",
		},
		{
			name: "M8 会議 VC の状態の取得が失敗", prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodChannel, discordtest.ChannelMeeting, errors.New("boom"))
			},
			wantSets: 0, wantReplyPrefix: "システムエラーです。",
		},
		{
			name: "M9 会議 VC が拒否の状態なら解除する",
			prepare: func(f *discordtest.Fake) {
				f.SetOverwrite(discordtest.ChannelMeeting, denyOverwrite())
			},
			wantSets: 1, wantDenySpeak: false, wantReplyPrefix: msgRelease,
		},
		{
			name: "M10 上書きの設定が失敗", voice: []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting)},
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodChannelPermissionSet, "", errors.New("boom"))
			},
			wantSets: 1, wantDenySpeak: true, wantReplyPrefix: "ミュート操作に失敗しました。",
		},
		{
			name: "M11 管理者だけ個別にミュートする",
			voice: []*discordgo.VoiceState{
				discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting),
				discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelMeeting),
				discordtest.InVoice(discordtest.UserAdmin2, discordtest.ChannelLobby),
			},
			wantSets: 1, wantDenySpeak: true, wantMutes: []string{"u-admin:true"}, wantReplyPrefix: msgMuted,
		},
		{
			name: "M12 解除で管理者とオーナーを個別に解除する",
			voice: []*discordgo.VoiceState{
				discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting),
				discordtest.InVoice(discordtest.UserOwner, discordtest.ChannelMeeting),
			},
			prepare: func(f *discordtest.Fake) {
				f.SetOverwrite(discordtest.ChannelMeeting, denyOverwrite())
			},
			wantSets: 1, wantMutes: []string{"u-admin:false", "u-owner:false"}, wantReplyPrefix: msgRelease,
		},
		{
			name: "M13 管理者の一部のミュートが失敗しても成功を返す",
			voice: []*discordgo.VoiceState{
				discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting),
				discordtest.InVoice(discordtest.UserAdmin2, discordtest.ChannelMeeting),
			},
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodGuildMemberMute, discordtest.UserAdmin, errors.New("boom"))
			},
			wantSets: 1, wantDenySpeak: true, wantMutes: []string{"u-admin:true", "u-admin2:true"}, wantReplyPrefix: msgMuted,
		},
		{
			name: "M14 管理者の判定が失敗した人は外して続ける",
			voice: []*discordgo.VoiceState{
				discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting),
				discordtest.InVoice(discordtest.UserAdmin2, discordtest.ChannelMeeting),
			},
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodGuildMember, discordtest.UserAdmin, errors.New("boom"))
			},
			wantSets: 1, wantDenySpeak: true, wantMutes: []string{"u-admin2:true"}, wantReplyPrefix: msgMuted,
		},
		{
			name: "M15 応答の送信が失敗しても panic しない",
			prepare: func(f *discordtest.Fake) {
				f.FailOn(discordtest.MethodChannelMessageSend, "", errors.New("boom"))
			},
			wantSets: 1, wantDenySpeak: true, wantReplyPrefix: msgMuted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(tc.mutate, tc.voice...)
			if tc.prepare != nil {
				tc.prepare(f)
			}

			chID := tc.channelID
			if chID == "" {
				chID = discordtest.ChannelControl
			}
			content := tc.content
			if content == "" {
				content = "m"
			}
			handleMessage(f, newMessage(chID, content, tc.bot))

			if tc.wantNoCalls {
				if n := len(f.Calls()); n != 0 {
					t.Fatalf("呼び出し回数: got %d, want 0", n)
				}
			}
			sets := f.CallsOf(discordtest.MethodChannelPermissionSet)
			if len(sets) != tc.wantSets {
				t.Fatalf("上書きの設定の回数: got %d, want %d", len(sets), tc.wantSets)
			}
			if tc.wantSets == 1 {
				if got := sets[0].Deny&discordgo.PermissionVoiceSpeak != 0; got != tc.wantDenySpeak {
					t.Errorf("設定後の SPEAK 拒否: got %t, want %t", got, tc.wantDenySpeak)
				}
			}
			// 管理者のミュートは並行に送るため、順序は比べない
			if got, want := slices.Sorted(slices.Values(f.MuteLog())), slices.Sorted(slices.Values(tc.wantMutes)); !slices.Equal(got, want) {
				t.Errorf("個別のミュート: got %v, want %v", got, tc.wantMutes)
			}

			sends := f.CallsOf(discordtest.MethodChannelMessageSend)
			if tc.wantReplyPrefix == "" {
				if len(sends) != 0 {
					t.Fatalf("応答の送信: got %d 件, want 0", len(sends))
				}
				return
			}
			if len(sends) != 1 {
				t.Fatalf("応答の送信: got %d 件, want 1", len(sends))
			}
			wantCh := tc.wantReplyCh
			if wantCh == "" {
				wantCh = discordtest.ChannelControl
			}
			if sends[0].ChannelID != wantCh {
				t.Errorf("応答の宛先: got %s, want %s", sends[0].ChannelID, wantCh)
			}
			if !strings.HasPrefix(sends[0].Content, tc.wantReplyPrefix) {
				t.Errorf("応答の本文: got %q, want 接頭辞 %q", sends[0].Content, tc.wantReplyPrefix)
			}
			if tc.wantReplyPrefix == msgMuted || tc.wantReplyPrefix == msgRelease {
				if !strings.HasSuffix(sends[0].Content, "s") {
					t.Errorf("経過時間の単位が無い: %q", sends[0].Content)
				}
			}
		})
	}
}

// 処理設計書 3.2 の内訳と同じ。管理者判定の回数は直していない。
func TestHandleMessageRESTCount(t *testing.T) {
	const people = 10
	var voice []*discordgo.VoiceState
	for i := 0; i < people; i++ {
		voice = append(voice, discordtest.InVoice(fmt.Sprintf("u-n%d", i), discordtest.ChannelMeeting))
	}
	f := discordtest.NewFixture(nil, voice...)
	for i := 0; i < people; i++ {
		f.AddMember(discordtest.GuildID, &discordgo.Member{
			User:  &discordgo.User{ID: fmt.Sprintf("u-n%d", i)},
			Roles: []string{discordtest.RoleMute},
		})
	}

	handleMessage(f, newMessage(discordtest.ChannelControl, "m", false))

	want := map[string]int{
		discordtest.MethodChannel:              1,
		discordtest.MethodChannelPermissionSet: 1,
		discordtest.MethodGuildMember:          10,
		discordtest.MethodGuildMemberMute:      0,
	}
	for method, n := range want {
		if got := len(f.CallsOf(method)); got != n {
			t.Errorf("%s の回数: got %d, want %d", method, got, n)
		}
	}
}

// メンバーがキャッシュにあれば、会議 VC の人数によらず REST の回数が変わらないことを確かめる。
func TestHandleMessageRESTCountWithCachedMembers(t *testing.T) {
	const people = 10
	var voice []*discordgo.VoiceState
	for i := 0; i < people; i++ {
		voice = append(voice, discordtest.InVoice(fmt.Sprintf("u-n%d", i), discordtest.ChannelMeeting))
	}
	voice = append(voice, discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting))
	f := discordtest.NewFixture(nil, voice...)
	for i := 0; i < people; i++ {
		f.AddCachedMember(discordtest.GuildID, &discordgo.Member{
			User:  &discordgo.User{ID: fmt.Sprintf("u-n%d", i)},
			Roles: []string{discordtest.RoleMute},
		})
	}
	f.AddCachedMember(discordtest.GuildID, &discordgo.Member{
		User:  &discordgo.User{ID: discordtest.UserAdmin},
		Roles: []string{discordtest.RoleAdmin},
	})

	handleMessage(f, newMessage(discordtest.ChannelControl, "m", false))

	want := map[string]int{
		discordtest.MethodChannel:              1,
		discordtest.MethodChannelPermissionSet: 1,
		discordtest.MethodGuildMember:          0,
		discordtest.MethodGuildMemberMute:      1,
	}
	for method, n := range want {
		if got := len(f.CallsOf(method)); got != n {
			t.Errorf("%s の回数: got %d, want %d", method, got, n)
		}
	}
}

// 2 つの m が同時に来ても、同じサーバーでは 1 組ずつ順に処理されることを確かめる。
func TestHandleMessageConcurrent(t *testing.T) {
	const n = 20
	f := discordtest.NewFixture(nil,
		discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting),
		discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelMeeting),
		discordtest.InVoice(discordtest.UserPlayer2, discordtest.ChannelMeeting),
	)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			handleMessage(f, newMessage(discordtest.ChannelControl, "m", false))
		}()
	}
	close(start)
	wg.Wait()

	// 上書きの設定・管理者のミュート・応答の 3 件だけを順に取り出す
	var ops []discordtest.Call
	for _, c := range f.Calls() {
		switch c.Method {
		case discordtest.MethodChannelPermissionSet, discordtest.MethodGuildMemberMute, discordtest.MethodChannelMessageSend:
			ops = append(ops, c)
		}
	}
	if len(ops) != 3*n {
		t.Fatalf("件数: got %d, want %d", len(ops), 3*n)
	}

	for k := 0; k < n; k++ {
		set, mute, send := ops[3*k], ops[3*k+1], ops[3*k+2]
		if set.Method != discordtest.MethodChannelPermissionSet || set.ChannelID != discordtest.ChannelMeeting {
			t.Fatalf("%d 組目の 1 件目: 上書きの設定ではない: %+v", k, set)
		}
		if mute.Method != discordtest.MethodGuildMemberMute || mute.UserID != discordtest.UserAdmin {
			t.Fatalf("%d 組目の 2 件目: 管理者のミュートではない: %+v", k, mute)
		}
		if send.Method != discordtest.MethodChannelMessageSend || send.ChannelID != discordtest.ChannelControl {
			t.Fatalf("%d 組目の 3 件目: 操作 ch への応答ではない: %+v", k, send)
		}

		wantMute := k%2 == 0
		denied := set.Deny&discordgo.PermissionVoiceSpeak != 0
		if denied != wantMute {
			t.Fatalf("%d 組目: 設定後の SPEAK 拒否 got %t, want %t", k, denied, wantMute)
		}
		if mute.Mute != wantMute {
			t.Fatalf("%d 組目: 管理者のミュート got %t, want %t", k, mute.Mute, wantMute)
		}
		wantPrefix := msgRelease
		if wantMute {
			wantPrefix = msgMuted
		}
		if !strings.HasPrefix(send.Content, wantPrefix) {
			t.Fatalf("%d 組目: 応答 got %q, want 接頭辞 %q", k, send.Content, wantPrefix)
		}
	}

	ch, err := f.Channel(discordtest.ChannelMeeting)
	if err != nil {
		t.Fatal(err)
	}
	if utils.IsChannelSpeakDenied(ch, discordtest.RoleMute) {
		t.Errorf("最終状態: 拒否が残っている (n が偶数なので解除で終わる)")
	}
}

// fakeReceiver は Answer の呼び出しを "ch:yes" の形で記録する。
type fakeReceiver struct {
	mu    sync.Mutex
	calls []string
}

func (r *fakeReceiver) Answer(channelID string, yes bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, fmt.Sprintf("%s:%t", channelID, yes))
}

func (r *fakeReceiver) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// y / n を自動停止の渡し先に回すことと、m の処理に入らないことを確かめる。
func TestHandleAnswer(t *testing.T) {
	cases := []struct {
		name      string
		channelID string // 空なら ChannelControl
		content   string
		bot       bool
		nilRecv   bool // true なら渡し先を nil にする
		want      []string
	}{
		{name: "Y1 操作 ch の y", content: "y", want: []string{"c-ctl:true"}},
		{name: "Y2 大文字と前後の空白", content: " N\n", want: []string{"c-ctl:false"}},
		{name: "Y3 他の ch の y", channelID: discordtest.ChannelOther, content: "y", want: nil},
		{name: "Y4 bot の y", content: "y", bot: true, want: nil},
		{name: "Y5 yes は無視", content: "yes", want: nil},
		{name: "Y6 渡し先が nil でも panic しない", content: "y", nilRecv: true, want: nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeReceiver{}
			if tc.nilRecv {
				SetAnswerReceiver(nil)
			} else {
				SetAnswerReceiver(r)
			}
			t.Cleanup(func() { SetAnswerReceiver(nil) })

			f := discordtest.NewFixture(nil)
			chID := tc.channelID
			if chID == "" {
				chID = discordtest.ChannelControl
			}
			handleMessage(f, newMessage(chID, tc.content, tc.bot))

			if got := r.got(); !slices.Equal(got, tc.want) {
				t.Errorf("渡された応答: got %v, want %v", got, tc.want)
			}
			if n := len(f.CallsOf(discordtest.MethodChannelPermissionSet)); n != 0 {
				t.Errorf("上書きの設定: got %d 件, want 0", n)
			}
			if n := len(f.CallsOf(discordtest.MethodChannelMessageSend)); n != 0 {
				t.Errorf("応答の送信: got %d 件, want 0", n)
			}
		})
	}
}
