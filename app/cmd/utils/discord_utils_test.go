package utils_test

import (
	"errors"
	"slices"
	"testing"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/cmd/utils/discordtest"

	"github.com/bwmarrin/discordgo"
)

// S は発言の許可・拒否のビット、V は VIEW_CHANNEL、C は CONNECT。
const (
	S = discordgo.PermissionVoiceSpeak
	C = discordgo.PermissionVoiceConnect
	V = discordgo.PermissionViewChannel
)

var errBoom = errors.New("boom")

// findOW は指定の ID と種別の上書きを返す。無ければ nil。
func findOW(ows []*discordgo.PermissionOverwrite, id string, t discordgo.PermissionOverwriteType) *discordgo.PermissionOverwrite {
	for _, ow := range ows {
		if ow.ID == id && ow.Type == t {
			return ow
		}
	}
	return nil
}

func TestSetChannelSpeakPermission(t *testing.T) {
	roleOW := func(id string, allow, deny int64) discordgo.PermissionOverwrite {
		return discordgo.PermissionOverwrite{ID: id, Type: discordgo.PermissionOverwriteTypeRole, Allow: allow, Deny: deny}
	}
	cases := []struct {
		name      string
		ows       []discordgo.PermissionOverwrite // 事前の上書き
		mute      bool
		failSet   bool // ChannelPermissionSet が失敗する
		wantCalls int
		wantAllow int64
		wantDeny  int64
		wantErr   bool
	}{
		{name: "S1 上書き無し・ミュート", mute: true, wantCalls: 1, wantAllow: 0, wantDeny: S},
		{name: "S2 上書き無し・解除", mute: false, wantCalls: 0},
		{name: "S3 0/0・ミュート", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, 0, 0)}, mute: true, wantCalls: 1, wantAllow: 0, wantDeny: S},
		{name: "S4 0/0・解除", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, 0, 0)}, mute: false, wantCalls: 1, wantAllow: 0, wantDeny: 0},
		{name: "S5 S/0・ミュート", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, S, 0)}, mute: true, wantCalls: 1, wantAllow: 0, wantDeny: S},
		{name: "S6 S/0・解除", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, S, 0)}, mute: false, wantCalls: 1, wantAllow: S, wantDeny: 0},
		{name: "S7 C/V・ミュート", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, C, V)}, mute: true, wantCalls: 1, wantAllow: C, wantDeny: V | S},
		{name: "S8 C/V|S・解除", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, C, V|S)}, mute: false, wantCalls: 1, wantAllow: C, wantDeny: V},
		{name: "S9 0/S・ミュート", ows: []discordgo.PermissionOverwrite{roleOW(discordtest.RoleMute, 0, S)}, mute: true, wantCalls: 1, wantAllow: 0, wantDeny: S},
		{name: "S10 メンバー型の上書きだけ・解除", ows: []discordgo.PermissionOverwrite{{ID: discordtest.RoleMute, Type: discordgo.PermissionOverwriteTypeMember, Deny: S}}, mute: false, wantCalls: 0},
		{name: "S11 別ロールの上書きだけ・ミュート", ows: []discordgo.PermissionOverwrite{roleOW("r-other", 0, V)}, mute: true, wantCalls: 1, wantAllow: 0, wantDeny: S},
		{name: "S13 ChannelPermissionSet が失敗・ミュート", mute: true, failSet: true, wantCalls: 1, wantAllow: 0, wantDeny: S, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			for _, ow := range tc.ows {
				f.SetOverwrite(discordtest.ChannelMeeting, ow)
			}
			if tc.failSet {
				f.FailOn(discordtest.MethodChannelPermissionSet, "", errBoom)
			}
			before, err := f.Channel(discordtest.ChannelMeeting)
			if err != nil {
				t.Fatal(err)
			}

			err = utils.SetChannelSpeakPermission(f, before, discordtest.RoleMute, tc.mute)
			if (err != nil) != tc.wantErr {
				t.Fatalf("エラー: got %v, want error=%t", err, tc.wantErr)
			}

			sets := f.CallsOf(discordtest.MethodChannelPermissionSet)
			if len(sets) != tc.wantCalls {
				t.Fatalf("ChannelPermissionSet の回数: got %d, want %d", len(sets), tc.wantCalls)
			}
			if tc.wantCalls == 1 {
				got := sets[0]
				if got.TargetID != discordtest.RoleMute || got.TargetType != discordgo.PermissionOverwriteTypeRole {
					t.Errorf("対象: got %s/%v, want %s/role", got.TargetID, got.TargetType, discordtest.RoleMute)
				}
				if got.Allow != tc.wantAllow || got.Deny != tc.wantDeny {
					t.Errorf("allow/deny: got %d/%d, want %d/%d", got.Allow, got.Deny, tc.wantAllow, tc.wantDeny)
				}
			}

			// RoleMute 以外の上書きは変わらないこと
			ch, err := f.Channel(discordtest.ChannelMeeting)
			if err != nil {
				t.Fatal(err)
			}
			for _, ow := range tc.ows {
				if ow.ID == discordtest.RoleMute && ow.Type == discordgo.PermissionOverwriteTypeRole {
					continue
				}
				got := findOW(ch.PermissionOverwrites, ow.ID, ow.Type)
				if got == nil || got.Allow != ow.Allow || got.Deny != ow.Deny {
					t.Errorf("他の上書きが変わった: %+v", got)
				}
			}
		})
	}
}

func TestIsChannelSpeakDenied(t *testing.T) {
	cases := []struct {
		name string
		ows  []discordgo.PermissionOverwrite
		want bool
	}{
		{name: "上書き無し", want: false},
		{name: "0/S は拒否", ows: []discordgo.PermissionOverwrite{{ID: discordtest.RoleMute, Type: discordgo.PermissionOverwriteTypeRole, Deny: S}}, want: true},
		{name: "0/V は拒否ではない", ows: []discordgo.PermissionOverwrite{{ID: discordtest.RoleMute, Type: discordgo.PermissionOverwriteTypeRole, Deny: V}}, want: false},
		{name: "S/0 は拒否ではない", ows: []discordgo.PermissionOverwrite{{ID: discordtest.RoleMute, Type: discordgo.PermissionOverwriteTypeRole, Allow: S}}, want: false},
		{name: "メンバー型の 0/S は対象外", ows: []discordgo.PermissionOverwrite{{ID: discordtest.RoleMute, Type: discordgo.PermissionOverwriteTypeMember, Deny: S}}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			for _, ow := range tc.ows {
				f.SetOverwrite(discordtest.ChannelMeeting, ow)
			}
			ch, err := f.Channel(discordtest.ChannelMeeting)
			if err != nil {
				t.Fatal(err)
			}
			if got := utils.IsChannelSpeakDenied(ch, discordtest.RoleMute); got != tc.want {
				t.Errorf("got %t, want %t", got, tc.want)
			}
		})
	}
}

func TestChannelNameFromID(t *testing.T) {
	t.Run("N1 キャッシュにある", func(t *testing.T) {
		f := discordtest.NewFixture(nil)
		got, err := utils.ChannelNameFromID(f, discordtest.ChannelControl)
		if err != nil || got != discordtest.NameControl {
			t.Fatalf("got %q, %v; want %q, nil", got, err, discordtest.NameControl)
		}
		if n := len(f.CallsOf(discordtest.MethodChannel)); n != 0 {
			t.Errorf("Channel の REST 回数: got %d, want 0", n)
		}
	})
	t.Run("N2 キャッシュが失敗すると REST に回す", func(t *testing.T) {
		f := discordtest.NewFixture(nil)
		f.FailOn(discordtest.MethodCachedChannel, discordtest.ChannelControl, discordgo.ErrStateNotFound)
		got, err := utils.ChannelNameFromID(f, discordtest.ChannelControl)
		if err != nil || got != discordtest.NameControl {
			t.Fatalf("got %q, %v; want %q, nil", got, err, discordtest.NameControl)
		}
		if n := len(f.CallsOf(discordtest.MethodChannel)); n != 1 {
			t.Errorf("Channel の REST 回数: got %d, want 1", n)
		}
	})
	t.Run("N3 無い ID はエラー", func(t *testing.T) {
		f := discordtest.NewFixture(nil)
		if _, err := utils.ChannelNameFromID(f, "c-ghost"); err == nil {
			t.Error("エラーが返らなかった")
		}
	})
}

func TestChannelIDFromName(t *testing.T) {
	cases := []struct {
		name    string
		arg     string
		fail    bool
		want    string
		wantErr bool
	}{
		{name: "一致", arg: discordtest.NameMeeting, want: discordtest.ChannelMeeting},
		{name: "末尾に空白があると一致しない", arg: discordtest.NameMeeting + " ", wantErr: true},
		{name: "guild の取得が失敗", arg: discordtest.NameMeeting, fail: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			if tc.fail {
				f.FailOn(discordtest.MethodCachedGuild, "", errBoom)
			}
			got, err := utils.ChannelIDFromName(f, discordtest.GuildID, tc.arg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("エラー: got %v, want error=%t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRoleIDFromName(t *testing.T) {
	cases := []struct {
		name    string
		arg     string
		fail    bool
		want    string
		wantErr bool
	}{
		{name: "一致", arg: discordtest.NameMuteRole, want: discordtest.RoleMute},
		{name: "末尾に空白があると一致しない", arg: discordtest.NameMuteRole + " ", wantErr: true},
		{name: "guild の取得が失敗", arg: discordtest.NameMuteRole, fail: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			if tc.fail {
				f.FailOn(discordtest.MethodCachedGuild, "", errBoom)
			}
			got, err := utils.RoleIDFromName(f, discordtest.GuildID, tc.arg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("エラー: got %v, want error=%t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsUserAdmin(t *testing.T) {
	cases := []struct {
		name    string
		userID  string
		fail    string // "member" なら GuildMember、"guild" なら CachedGuild が失敗する
		want    bool
		wantErr bool
	}{
		{name: "ADMINISTRATOR のロール", userID: discordtest.UserAdmin, want: true},
		{name: "通常のプレイヤー", userID: discordtest.UserPlayer1, want: false},
		{name: "サーバーオーナー", userID: discordtest.UserOwner, want: true},
		{name: "管理者とミュート対象のロールを両方持つ", userID: discordtest.UserAdmin2, want: true},
		{name: "メンバーの取得が失敗", userID: discordtest.UserAdmin, fail: "member", want: false, wantErr: true},
		{name: "guild の取得が失敗", userID: discordtest.UserAdmin, fail: "guild", want: false, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			switch tc.fail {
			case "member":
				f.FailOn(discordtest.MethodGuildMember, tc.userID, errBoom)
			case "guild":
				f.FailOn(discordtest.MethodCachedGuild, "", errBoom)
			}
			got, err := utils.IsUserAdmin(f, discordtest.GuildID, tc.userID)
			if (err != nil) != tc.wantErr {
				t.Fatalf("エラー: got %v, want error=%t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %t, want %t", got, tc.want)
			}
		})
	}
}

// キャッシュにメンバーがあれば REST を呼ばず、キャッシュのロールで判定することを確かめる。
func TestIsUserAdminUsesCache(t *testing.T) {
	cases := []struct {
		name          string
		cachedRoles   []string // キャッシュに入れるロール。REST 側のロールとは食い違わせる
		want          bool
		wantRESTCalls int
	}{
		{name: "キャッシュでは管理者", cachedRoles: []string{discordtest.RoleAdmin}, want: true, wantRESTCalls: 0},
		{name: "キャッシュではロール無し", cachedRoles: []string{}, want: false, wantRESTCalls: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil)
			// REST 側の UserPlayer1 は RoleMute だけを持つ。キャッシュのロールで判定されれば結果が変わる
			f.AddCachedMember(discordtest.GuildID, &discordgo.Member{User: &discordgo.User{ID: discordtest.UserPlayer1}, Roles: tc.cachedRoles})

			got, err := utils.IsUserAdmin(f, discordtest.GuildID, discordtest.UserPlayer1)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %t, want %t", got, tc.want)
			}
			if n := len(f.CallsOf(discordtest.MethodGuildMember)); n != tc.wantRESTCalls {
				t.Errorf("GuildMember の回数: got %d, want %d", n, tc.wantRESTCalls)
			}
		})
	}

	t.Run("キャッシュの取得が失敗したら REST で判定する", func(t *testing.T) {
		f := discordtest.NewFixture(nil)
		f.FailOn(discordtest.MethodCachedMember, "", errBoom)

		got, err := utils.IsUserAdmin(f, discordtest.GuildID, discordtest.UserAdmin)
		if err != nil {
			t.Fatal(err)
		}
		if !got {
			t.Errorf("got false, want true")
		}
		if n := len(f.CallsOf(discordtest.MethodGuildMember)); n != 1 {
			t.Errorf("GuildMember の回数: got %d, want 1", n)
		}
	})
}

func TestGetAdminUserIDsInVoiceChannel(t *testing.T) {
	cases := []struct {
		name            string
		voice           []*discordgo.VoiceState
		prepare         func(f *discordtest.Fake)
		wantIDs         []string
		wantErr         bool
		wantMemberCalls int // GuildMember の回数
	}{
		{
			name:            "G1 会議の管理者だけを返す",
			voice:           []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting), discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelMeeting), discordtest.InVoice(discordtest.UserAdmin2, discordtest.ChannelLobby)},
			wantIDs:         []string{discordtest.UserAdmin},
			wantMemberCalls: 2,
		},
		{
			name:            "G2 管理者 0 人はエラーにしない",
			voice:           []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelMeeting), discordtest.InVoice(discordtest.UserPlayer2, discordtest.ChannelMeeting)},
			wantMemberCalls: 2,
		},
		{
			name:            "G3 ボイス状態が無い",
			wantMemberCalls: 0,
		},
		{
			name:    "G4 guild の取得が失敗",
			voice:   []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting)},
			prepare: func(f *discordtest.Fake) { f.FailOn(discordtest.MethodCachedGuild, "", errBoom) },
			wantErr: true,
		},
		{
			name:            "G5 名前を引けない人は外して続ける",
			voice:           []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserPlayer1, "c-ghost"), discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting)},
			wantIDs:         []string{discordtest.UserAdmin},
			wantErr:         true,
			wantMemberCalls: 1,
		},
		{
			name:            "G6 判定に失敗した人は外して続ける",
			voice:           []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserAdmin, discordtest.ChannelMeeting), discordtest.InVoice(discordtest.UserAdmin2, discordtest.ChannelMeeting)},
			prepare:         func(f *discordtest.Fake) { f.FailOn(discordtest.MethodGuildMember, discordtest.UserAdmin, errBoom) },
			wantIDs:         []string{discordtest.UserAdmin2},
			wantErr:         true,
			wantMemberCalls: 2,
		},
		{
			name:            "G7 サーバーオーナーも管理者として返す",
			voice:           []*discordgo.VoiceState{discordtest.InVoice(discordtest.UserOwner, discordtest.ChannelMeeting)},
			wantIDs:         []string{discordtest.UserOwner},
			wantMemberCalls: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := discordtest.NewFixture(nil, tc.voice...)
			if tc.prepare != nil {
				tc.prepare(f)
			}
			ids, err := utils.GetAdminUserIDsInVoiceChannel(f, discordtest.GuildID, discordtest.NameMeeting)
			if (err != nil) != tc.wantErr {
				t.Fatalf("エラー: got %v, want error=%t", err, tc.wantErr)
			}
			if !slices.Equal(ids, tc.wantIDs) {
				t.Errorf("ID: got %v, want %v", ids, tc.wantIDs)
			}
			if n := len(f.CallsOf(discordtest.MethodGuildMember)); n != tc.wantMemberCalls {
				t.Errorf("GuildMember の回数: got %d, want %d", n, tc.wantMemberCalls)
			}
		})
	}
}
