package utils

import (
	"slices"

	"github.com/bwmarrin/discordgo"
)

// DiscordClient は bot が使う Discord 操作の集まり。
// キャッシュは State をそのまま渡さず、写しを返す。Cached で始まるメソッドは、写したフィールドだけを返す。
// 足すのは bot が実際に呼ぶ操作だけ。
type DiscordClient interface {
	CachedGuildIDs() []string                                       // キャッシュのみ。REST は呼ばない。bot が入っているサーバーの ID
	CachedGuild(guildID string) (*discordgo.Guild, error)           // キャッシュのみ。REST は呼ばない。写しを返す
	CachedChannel(channelID string) (*discordgo.Channel, error)     // キャッシュのみ。REST は呼ばない。写しを返す
	CachedMember(guildID, userID string) (*discordgo.Member, error) // キャッシュのみ。REST は呼ばない。ID とロールだけの写しを返す
	Channel(channelID string) (*discordgo.Channel, error)           // REST
	ChannelPermissionSet(channelID, targetID string, targetType discordgo.PermissionOverwriteType, allow, deny int64) error
	GuildMember(guildID, userID string) (*discordgo.Member, error)
	GuildMemberMute(guildID, userID string, mute bool) error
	ChannelMessageSend(channelID, content string) error
}

// SessionClient は *discordgo.Session で DiscordClient を実装する本番用の実装。
type SessionClient struct{ s *discordgo.Session }

// NewSessionClient は discordgo のセッションから本番用の実装を作る。
func NewSessionClient(s *discordgo.Session) *SessionClient {
	return &SessionClient{s: s}
}

var _ DiscordClient = (*SessionClient)(nil)

// CachedGuildIDs は bot が入っているサーバーの ID を、新しい slice に写して返す。
// State.Guilds は GuildAdd の中で書き換わるため、読み取りロックの中で写す。
func (c *SessionClient) CachedGuildIDs() []string {
	c.s.State.RLock()
	defer c.s.State.RUnlock()
	ids := make([]string, 0, len(c.s.State.Guilds))
	for _, g := range c.s.State.Guilds {
		ids = append(ids, g.ID)
	}
	return ids
}

// CachedGuild はキャッシュのサーバー情報を、bot が使うフィールドだけ写して返す。
// ボイス状態は、その人が bot かどうかの印 (Member.User.Bot) も写す。印が分からない人は Member を nil のままにする。
// State.Guild はロックを外してから共有のポインタを返す。discordgo はボイス状態などを State のロックの中で書き換えるため、読み取りロックの中で写す。
func (c *SessionClient) CachedGuild(guildID string) (*discordgo.Guild, error) {
	g, err := c.s.State.Guild(guildID)
	if err != nil {
		return nil, err
	}
	c.s.State.RLock()
	defer c.s.State.RUnlock()
	cp := &discordgo.Guild{ID: g.ID, OwnerID: g.OwnerID}
	for _, ch := range g.Channels {
		cp.Channels = append(cp.Channels, &discordgo.Channel{ID: ch.ID, GuildID: ch.GuildID, Name: ch.Name, Type: ch.Type})
	}
	for _, r := range g.Roles {
		cp.Roles = append(cp.Roles, &discordgo.Role{ID: r.ID, Name: r.Name, Permissions: r.Permissions})
	}
	// GUILD_CREATE のボイス状態は member を持たないことがあるため、サーバーのメンバーから bot の印を引けるようにする
	bots := make(map[string]bool, len(g.Members))
	for _, m := range g.Members {
		if m != nil && m.User != nil {
			bots[m.User.ID] = m.User.Bot
		}
	}
	for _, vs := range g.VoiceStates {
		cv := &discordgo.VoiceState{GuildID: vs.GuildID, ChannelID: vs.ChannelID, UserID: vs.UserID}
		if vs.Member != nil && vs.Member.User != nil {
			cv.Member = &discordgo.Member{User: &discordgo.User{ID: vs.Member.User.ID, Bot: vs.Member.User.Bot}}
		} else if bot, ok := bots[vs.UserID]; ok {
			cv.Member = &discordgo.Member{User: &discordgo.User{ID: vs.UserID, Bot: bot}}
		}
		cp.VoiceStates = append(cp.VoiceStates, cv)
	}
	return cp, nil
}

// CachedChannel はキャッシュのチャンネルを、bot が使うフィールドだけ写して返す。
// 共有のポインタを返さない理由は CachedGuild と同じ。
func (c *SessionClient) CachedChannel(channelID string) (*discordgo.Channel, error) {
	ch, err := c.s.State.Channel(channelID)
	if err != nil {
		return nil, err
	}
	c.s.State.RLock()
	defer c.s.State.RUnlock()
	return &discordgo.Channel{ID: ch.ID, GuildID: ch.GuildID, Name: ch.Name, Type: ch.Type}, nil
}

// CachedMember はキャッシュのメンバーを、ユーザー ID とロールだけ写して返す。無ければ discordgo.ErrStateNotFound を返す。
// 先にボイス状態のメンバーを見る。VOICE_STATE_UPDATE が運ぶメンバーは、VC に入った時点のロールを持つ。
// 無ければ GUILD_CREATE で受け取ったメンバーを見る。bot は GUILD_MEMBERS の Intent を持たないため、どちらもロールの変更を後から受け取らない。
func (c *SessionClient) CachedMember(guildID, userID string) (*discordgo.Member, error) {
	if m, ok := c.voiceStateMember(guildID, userID); ok {
		return m, nil
	}
	// State.Member は中で読み取りロックを取るため、自分のロックの外で呼ぶ
	m, err := c.s.State.Member(guildID, userID)
	if err != nil {
		return nil, err
	}
	c.s.State.RLock()
	defer c.s.State.RUnlock()
	return copyMemberRoles(guildID, userID, m), nil
}

// voiceStateMember は、サーバーのボイス状態にあるメンバーの写しを返す。無ければ false を返す。
func (c *SessionClient) voiceStateMember(guildID, userID string) (*discordgo.Member, bool) {
	g, err := c.s.State.Guild(guildID)
	if err != nil {
		return nil, false
	}
	c.s.State.RLock()
	defer c.s.State.RUnlock()
	for _, vs := range g.VoiceStates {
		if vs.UserID == userID && vs.Member != nil {
			return copyMemberRoles(guildID, userID, vs.Member), true
		}
	}
	return nil, false
}

// copyMemberRoles はメンバーのユーザー ID とロールだけを写す。呼び出し側は State の読み取りロックを持つこと。
func copyMemberRoles(guildID, userID string, m *discordgo.Member) *discordgo.Member {
	return &discordgo.Member{GuildID: guildID, User: &discordgo.User{ID: userID}, Roles: slices.Clone(m.Roles)}
}

// Channel はチャンネルを REST で取得する。
func (c *SessionClient) Channel(channelID string) (*discordgo.Channel, error) {
	return c.s.Channel(channelID)
}

// ChannelPermissionSet はチャンネルの権限の上書きを REST で設定する。
func (c *SessionClient) ChannelPermissionSet(channelID, targetID string, targetType discordgo.PermissionOverwriteType, allow, deny int64) error {
	return c.s.ChannelPermissionSet(channelID, targetID, targetType, allow, deny)
}

// GuildMember はサーバーのメンバーを REST で取得する。
func (c *SessionClient) GuildMember(guildID, userID string) (*discordgo.Member, error) {
	return c.s.GuildMember(guildID, userID)
}

// GuildMemberMute はユーザー単位のサーバーミュートを REST で設定する。
func (c *SessionClient) GuildMemberMute(guildID, userID string, mute bool) error {
	return c.s.GuildMemberMute(guildID, userID, mute)
}

// ChannelMessageSend はチャンネルにメッセージを REST で送る。送ったメッセージは返さない。
func (c *SessionClient) ChannelMessageSend(channelID, content string) error {
	_, err := c.s.ChannelMessageSend(channelID, content)
	return err
}
