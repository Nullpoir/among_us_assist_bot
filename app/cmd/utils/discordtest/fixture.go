package discordtest

import "github.com/bwmarrin/discordgo"

// テスト用のサーバー構成。名前は configs の設定に入れて使う。
const (
	GuildID = "g1"

	ChannelControl = "c-ctl"   // テキスト。m を受け付ける
	ChannelOther   = "c-other" // テキスト。m を受け付けない
	ChannelLobby   = "c-lobby" // ボイス。ロビー
	ChannelMeeting = "c-meet"  // ボイス。会議
	ChannelWork    = "c-work"  // ボイス。ロビーでも会議でもない

	NameControl  = "bot操作"
	NameLobby    = "ロビー"
	NameMeeting  = "会議室"
	NameMuteRole = "参加者"

	RoleMute  = "r-mute"  // SPEAK と VIEW_CHANNEL を持つ。ミュート対象
	RoleAdmin = "r-admin" // ADMINISTRATOR と VIEW_CHANNEL を持つ

	UserOwner   = "u-owner"  // ロール無し。サーバーオーナー
	UserAdmin   = "u-admin"  // ロール RoleAdmin
	UserAdmin2  = "u-admin2" // ロール RoleAdmin と RoleMute
	UserPlayer1 = "u-p1"     // ロール RoleMute
	UserPlayer2 = "u-p2"     // ロール RoleMute
	UserBot     = "u-bot"    // bot。BotInVoice で使う。メンバーには入れない
)

// InVoice は指定のチャンネルにいるボイス状態を返す。
func InVoice(userID, channelID string) *discordgo.VoiceState {
	return &discordgo.VoiceState{GuildID: GuildID, ChannelID: channelID, UserID: userID}
}

// BotInVoice は指定のチャンネルにいる bot のボイス状態を返す。Member に bot の印を付ける。
func BotInVoice(userID, channelID string) *discordgo.VoiceState {
	vs := InVoice(userID, channelID)
	vs.Member = &discordgo.Member{User: &discordgo.User{ID: userID, Bot: true}}
	return vs
}

// NewFixture は上の表のサーバーを入れた fake を作る。
// mutate が nil でなければ、fake に入れる前にサーバーを書き換える。
// 会議 VC には上書きを置かない (発言可能の状態から始まる)。
func NewFixture(mutate func(g *discordgo.Guild), vs ...*discordgo.VoiceState) *Fake {
	g := &discordgo.Guild{
		ID:      GuildID,
		OwnerID: UserOwner,
		Channels: []*discordgo.Channel{
			{ID: ChannelControl, GuildID: GuildID, Name: NameControl, Type: discordgo.ChannelTypeGuildText},
			{ID: ChannelOther, GuildID: GuildID, Name: "雑談", Type: discordgo.ChannelTypeGuildText},
			{ID: ChannelLobby, GuildID: GuildID, Name: NameLobby, Type: discordgo.ChannelTypeGuildVoice},
			{ID: ChannelMeeting, GuildID: GuildID, Name: NameMeeting, Type: discordgo.ChannelTypeGuildVoice},
			{ID: ChannelWork, GuildID: GuildID, Name: "作業部屋", Type: discordgo.ChannelTypeGuildVoice},
		},
		Roles: []*discordgo.Role{
			{ID: RoleMute, Name: NameMuteRole, Permissions: discordgo.PermissionVoiceSpeak | discordgo.PermissionViewChannel},
			{ID: RoleAdmin, Name: "管理", Permissions: discordgo.PermissionAdministrator | discordgo.PermissionViewChannel},
		},
		VoiceStates: vs,
	}
	if mutate != nil {
		mutate(g)
	}

	f := New()
	f.AddGuild(g)
	f.AddMember(GuildID, member(UserOwner))
	f.AddMember(GuildID, member(UserAdmin, RoleAdmin))
	f.AddMember(GuildID, member(UserAdmin2, RoleAdmin, RoleMute))
	f.AddMember(GuildID, member(UserPlayer1, RoleMute))
	f.AddMember(GuildID, member(UserPlayer2, RoleMute))
	return f
}

// RemoveChannel は g からチャンネルを取り除く。mutate の中で使う。
func RemoveChannel(g *discordgo.Guild, id string) {
	var kept []*discordgo.Channel
	for _, ch := range g.Channels {
		if ch.ID != id {
			kept = append(kept, ch)
		}
	}
	g.Channels = kept
}

// RemoveRole は g からロールを取り除く。mutate の中で使う。
func RemoveRole(g *discordgo.Guild, id string) {
	var kept []*discordgo.Role
	for _, r := range g.Roles {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	g.Roles = kept
}

// member はテスト用のメンバーを作る。
func member(userID string, roles ...string) *discordgo.Member {
	return &discordgo.Member{User: &discordgo.User{ID: userID}, Roles: roles}
}
