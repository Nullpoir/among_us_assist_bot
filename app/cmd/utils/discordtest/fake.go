// Package discordtest は utils.DiscordClient の手書きの fake と、テスト用のサーバー構成を置く。
// テストからだけ使い、main からは参照しない。
package discordtest

import (
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sync"

	"among_us_assist_bot/cmd/utils"

	"github.com/bwmarrin/discordgo"
)

// Call.Method に入る値。DiscordClient のメソッド名と同じ。
const (
	MethodCachedGuildIDs       = "CachedGuildIDs"
	MethodCachedGuild          = "CachedGuild"
	MethodCachedChannel        = "CachedChannel"
	MethodCachedMember         = "CachedMember"
	MethodChannel              = "Channel"
	MethodChannelPermissionSet = "ChannelPermissionSet"
	MethodGuildMember          = "GuildMember"
	MethodGuildMemberMute      = "GuildMemberMute"
	MethodChannelMessageSend   = "ChannelMessageSend"
)

// Call は 1 回の呼び出しの記録。メソッドごとに使う欄だけ埋める。
type Call struct {
	Method     string
	GuildID    string
	ChannelID  string
	UserID     string
	TargetID   string
	TargetType discordgo.PermissionOverwriteType
	Allow      int64
	Deny       int64
	Mute       bool
	Content    string
}

// Fake はメモリ上のサーバー情報を返し、全呼び出しを順に記録する。
// 複数の goroutine から同時に呼んでも安全。
type Fake struct {
	mu       sync.Mutex
	guilds   map[string]*discordgo.Guild
	channels map[string]*discordgo.Channel // 上書きの現在値を持つ。AddGuild が複製を入れる
	members  map[string]*discordgo.Member  // REST で返すメンバー。キーは guildID + "/" + userID
	cached   map[string]*discordgo.Member  // キャッシュで返すメンバー。キーは members と同じ
	errs     map[string]error              // キーは method + "|" + id
	calls    []Call
}

var _ utils.DiscordClient = (*Fake)(nil)

// New は空の fake を作る。
func New() *Fake {
	return &Fake{
		guilds:   make(map[string]*discordgo.Guild),
		channels: make(map[string]*discordgo.Channel),
		members:  make(map[string]*discordgo.Member),
		cached:   make(map[string]*discordgo.Member),
		errs:     make(map[string]error),
	}
}

// injected は method と id に注入された失敗を返す。id 指定が無ければ、そのメソッドの全呼び出しの失敗を返す。
// 呼び出し側は f.mu を持っていること。
func (f *Fake) injected(method, id string) error {
	if err := f.errs[method+"|"+id]; err != nil {
		return err
	}
	return f.errs[method+"|"]
}

// CachedGuildIDs は登録したサーバーの ID を昇順に返す。
func (f *Fake) CachedGuildIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodCachedGuildIDs})
	return slices.Sorted(maps.Keys(f.guilds))
}

// CachedGuild は注入した失敗を返すか、キャッシュのサーバー情報を返す。
func (f *Fake) CachedGuild(guildID string) (*discordgo.Guild, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodCachedGuild, GuildID: guildID})
	if err := f.injected(MethodCachedGuild, guildID); err != nil {
		return nil, err
	}
	g, ok := f.guilds[guildID]
	if !ok {
		return nil, discordgo.ErrStateNotFound
	}
	return g, nil
}

// CachedChannel は注入した失敗を返すか、キャッシュのチャンネルの複製を返す。
func (f *Fake) CachedChannel(channelID string) (*discordgo.Channel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodCachedChannel, ChannelID: channelID})
	if err := f.injected(MethodCachedChannel, channelID); err != nil {
		return nil, err
	}
	ch, ok := f.channels[channelID]
	if !ok {
		return nil, discordgo.ErrStateNotFound
	}
	return copyChannel(ch), nil
}

// CachedMember は注入した失敗を返すか、AddCachedMember で入れたメンバーを返す。無ければ discordgo.ErrStateNotFound を返す。
func (f *Fake) CachedMember(guildID, userID string) (*discordgo.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodCachedMember, GuildID: guildID, UserID: userID})
	if err := f.injected(MethodCachedMember, userID); err != nil {
		return nil, err
	}
	m, ok := f.cached[guildID+"/"+userID]
	if !ok {
		return nil, discordgo.ErrStateNotFound
	}
	return m, nil
}

// Channel は注入した失敗を返すか、チャンネルの複製を返す (REST の代わり)。
func (f *Fake) Channel(channelID string) (*discordgo.Channel, error) {
	// 排他が無いときに食い違いを出やすくするため、ロックの前に譲る
	runtime.Gosched()

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodChannel, ChannelID: channelID})
	if err := f.injected(MethodChannel, channelID); err != nil {
		return nil, err
	}
	ch, ok := f.channels[channelID]
	if !ok {
		return nil, errors.New("discordtest: チャンネルが無い: " + channelID)
	}
	return copyChannel(ch), nil
}

// ChannelPermissionSet は注入した失敗を返すか、上書きを置き換えるか足す。
func (f *Fake) ChannelPermissionSet(channelID, targetID string, targetType discordgo.PermissionOverwriteType, allow, deny int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{
		Method: MethodChannelPermissionSet, ChannelID: channelID,
		TargetID: targetID, TargetType: targetType, Allow: allow, Deny: deny,
	})
	if err := f.injected(MethodChannelPermissionSet, channelID); err != nil {
		return err
	}
	ch, ok := f.channels[channelID]
	if !ok {
		return errors.New("discordtest: チャンネルが無い: " + channelID)
	}
	upsertOverwrite(ch, discordgo.PermissionOverwrite{ID: targetID, Type: targetType, Allow: allow, Deny: deny})
	return nil
}

// GuildMember は注入した失敗を返すか、メンバーを返す。
func (f *Fake) GuildMember(guildID, userID string) (*discordgo.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodGuildMember, GuildID: guildID, UserID: userID})
	if err := f.injected(MethodGuildMember, userID); err != nil {
		return nil, err
	}
	m, ok := f.members[guildID+"/"+userID]
	if !ok {
		return nil, errors.New("discordtest: メンバーが無い: " + userID)
	}
	return m, nil
}

// GuildMemberMute は注入した失敗を返すか、nil を返す。状態は持たない。
func (f *Fake) GuildMemberMute(guildID, userID string, mute bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodGuildMemberMute, GuildID: guildID, UserID: userID, Mute: mute})
	return f.injected(MethodGuildMemberMute, userID)
}

// ChannelMessageSend は注入した失敗を返すか、nil を返す。送った内容は記録に残す。
func (f *Fake) ChannelMessageSend(channelID, content string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, Call{Method: MethodChannelMessageSend, ChannelID: channelID, Content: content})
	return f.injected(MethodChannelMessageSend, channelID)
}

// AddGuild は fake にサーバーを入れる。handler を呼ぶ前にだけ使う。
// g.Channels の各チャンネルは複製して入れる。
func (f *Fake) AddGuild(g *discordgo.Guild) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.guilds[g.ID] = g
	for _, ch := range g.Channels {
		f.channels[ch.ID] = copyChannel(ch)
	}
}

// AddMember はサーバーのメンバーを入れる。キーは guildID と m.User.ID。
func (f *Fake) AddMember(guildID string, m *discordgo.Member) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.members[guildID+"/"+m.User.ID] = m
}

// AddCachedMember はキャッシュにあるメンバーを入れる。キーは guildID と m.User.ID。
// 入れないメンバーは CachedMember で見つからず、REST (GuildMember) の側を使う。
func (f *Fake) AddCachedMember(guildID string, m *discordgo.Member) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.cached[guildID+"/"+m.User.ID] = m
}

// SetOverwrite はチャンネルに権限の上書きを置く。記録には残さない。チャンネルが無ければ panic する。
func (f *Fake) SetOverwrite(channelID string, ow discordgo.PermissionOverwrite) {
	f.mu.Lock()
	defer f.mu.Unlock()

	ch, ok := f.channels[channelID]
	if !ok {
		panic("discordtest: チャンネルが無い: " + channelID)
	}
	upsertOverwrite(ch, ow)
}

// SetVoiceStates はサーバーのボイス状態を、渡した分に置き換える。記録には残さない。サーバーが無ければ panic する。
func (f *Fake) SetVoiceStates(guildID string, vs ...*discordgo.VoiceState) {
	f.mu.Lock()
	defer f.mu.Unlock()

	g, ok := f.guilds[guildID]
	if !ok {
		panic("discordtest: サーバーが無い: " + guildID)
	}
	g.VoiceStates = slices.Clone(vs)
}

// FailOn は指定したメソッドの呼び出しに失敗を注入する。id が "" なら、そのメソッドの全呼び出しで失敗する。
func (f *Fake) FailOn(method, id string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.errs[method+"|"+id] = err
}

// Calls は記録した呼び出しの複製を、呼ばれた順に返す。
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]Call, len(f.calls))
	copy(out, f.calls)
	return out
}

// CallsOf は指定したメソッドの記録だけを、呼ばれた順に返す。
func (f *Fake) CallsOf(method string) []Call {
	var out []Call
	for _, c := range f.Calls() {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// MuteLog は GuildMemberMute の記録を "ユーザー ID:状態" の形で、呼ばれた順に返す。
func (f *Fake) MuteLog() []string {
	var out []string
	for _, c := range f.CallsOf(MethodGuildMemberMute) {
		out = append(out, fmt.Sprintf("%s:%t", c.UserID, c.Mute))
	}
	return out
}

// copyChannel はチャンネルを複製する。上書きの要素も新しい構造体に写す。
func copyChannel(ch *discordgo.Channel) *discordgo.Channel {
	cp := *ch
	cp.PermissionOverwrites = nil
	for _, ow := range ch.PermissionOverwrites {
		o := *ow
		cp.PermissionOverwrites = append(cp.PermissionOverwrites, &o)
	}
	return &cp
}

// upsertOverwrite は ID と Type が一致する上書きの Allow と Deny を置き換える。無ければ末尾に足す。
func upsertOverwrite(ch *discordgo.Channel, ow discordgo.PermissionOverwrite) {
	for _, cur := range ch.PermissionOverwrites {
		if cur.ID == ow.ID && cur.Type == ow.Type {
			cur.Allow = ow.Allow
			cur.Deny = ow.Deny
			return
		}
	}
	ch.PermissionOverwrites = append(ch.PermissionOverwrites, &ow)
}
