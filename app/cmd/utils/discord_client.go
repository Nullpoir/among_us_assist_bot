package utils

import (
	"github.com/bwmarrin/discordgo"
)

// DiscordClient は bot が使う Discord 操作の集まり。
// キャッシュは State をそのまま渡さず、写しを返す。Cached で始まるメソッドは、写したフィールドだけを返す。
// 足すのは bot が実際に呼ぶ操作だけ。
type DiscordClient interface {
	CachedGuild(guildID string) (*discordgo.Guild, error)       // キャッシュのみ。REST は呼ばない。写しを返す
	CachedChannel(channelID string) (*discordgo.Channel, error) // キャッシュのみ。REST は呼ばない。写しを返す
	Channel(channelID string) (*discordgo.Channel, error)       // REST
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

// CachedGuild はキャッシュのサーバー情報を、bot が使うフィールドだけ写して返す。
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
	for _, vs := range g.VoiceStates {
		cp.VoiceStates = append(cp.VoiceStates, &discordgo.VoiceState{GuildID: vs.GuildID, ChannelID: vs.ChannelID, UserID: vs.UserID})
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
