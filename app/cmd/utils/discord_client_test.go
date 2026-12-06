package utils

import (
	"slices"
	"sync"
	"testing"

	"github.com/bwmarrin/discordgo"
)

// CachedGuildIDs は bot が入っているサーバーの ID を、入った数だけ返す。
func TestCachedGuildIDs(t *testing.T) {
	s, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"g1", "g2"} {
		if err := s.State.GuildAdd(&discordgo.Guild{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	c := NewSessionClient(s)

	got := c.CachedGuildIDs()
	slices.Sort(got)
	if want := []string{"g1", "g2"}; !slices.Equal(got, want) {
		t.Errorf("CachedGuildIDs: got %v, want %v", got, want)
	}
}

// CachedGuild のボイス状態は、bot かどうかの印を写す。
// 印は Member が付いていればそれを、付いていなければ Guild.Members の同じ人を見る。どちらにも無ければ Member は nil のまま。
func TestCachedGuildCopiesBotFlag(t *testing.T) {
	const guildID = "g1"

	s, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.State.GuildAdd(&discordgo.Guild{
		ID: guildID,
		Members: []*discordgo.Member{
			{User: &discordgo.User{ID: "u2", Bot: true}},
		},
		VoiceStates: []*discordgo.VoiceState{
			{GuildID: guildID, ChannelID: "c1", UserID: "u1", Member: &discordgo.Member{User: &discordgo.User{ID: "u1", Bot: true}}},
			{GuildID: guildID, ChannelID: "c1", UserID: "u2"},
			{GuildID: guildID, ChannelID: "c1", UserID: "u3"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	c := NewSessionClient(s)

	g, err := c.CachedGuild(guildID)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.VoiceStates) != 3 {
		t.Fatalf("ボイス状態の数: got %d, want 3", len(g.VoiceStates))
	}

	// Member を持つ人 (bot)
	if vs := g.VoiceStates[0]; vs.Member == nil || vs.Member.User == nil || vs.Member.User.ID != "u1" || !vs.Member.User.Bot {
		t.Errorf("Member を持つ bot の写しが違う: %+v", vs.Member)
	}
	// Member が無く、Guild.Members に bot として居る人
	if vs := g.VoiceStates[1]; vs.Member == nil || vs.Member.User == nil || vs.Member.User.ID != "u2" || !vs.Member.User.Bot {
		t.Errorf("Guild.Members から引いた bot の写しが違う: %+v", vs.Member)
	}
	// どちらにも無い人は、印が分からないので Member は nil
	if vs := g.VoiceStates[2]; vs.Member != nil {
		t.Errorf("印が分からない人の Member は nil のはず: %+v", vs.Member)
	}
}

// CachedGuild と CachedChannel は、bot が使うフィールドを State の値と同じ値で写して返す。
// 写しから落ちたフィールドがあれば、ここで気づけるようにする。接続はしない。
func TestCachedCopiesKeepUsedFields(t *testing.T) {
	const guildID = "g1"

	s, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.State.GuildAdd(&discordgo.Guild{
		ID:       guildID,
		OwnerID:  "u-owner",
		Channels: []*discordgo.Channel{{ID: "c1", GuildID: guildID, Name: "ロビー", Type: discordgo.ChannelTypeGuildVoice}},
		Roles:    []*discordgo.Role{{ID: "r1", Name: "参加者", Permissions: discordgo.PermissionVoiceSpeak}},
		VoiceStates: []*discordgo.VoiceState{
			{GuildID: guildID, ChannelID: "c1", UserID: "u1"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	c := NewSessionClient(s)

	g, err := c.CachedGuild(guildID)
	if err != nil {
		t.Fatal(err)
	}
	if g.ID != guildID {
		t.Errorf("サーバーの ID: got %q, want %q", g.ID, guildID)
	}
	if g.OwnerID != "u-owner" {
		t.Errorf("OwnerID: got %q, want %q", g.OwnerID, "u-owner")
	}

	if len(g.Channels) != 1 {
		t.Fatalf("チャンネル数: got %d, want 1", len(g.Channels))
	}
	if ch := g.Channels[0]; ch.ID != "c1" || ch.GuildID != guildID || ch.Name != "ロビー" || ch.Type != discordgo.ChannelTypeGuildVoice {
		t.Errorf("写したチャンネルが違う: %+v", ch)
	}

	if len(g.Roles) != 1 {
		t.Fatalf("ロール数: got %d, want 1", len(g.Roles))
	}
	if r := g.Roles[0]; r.ID != "r1" || r.Name != "参加者" || r.Permissions != discordgo.PermissionVoiceSpeak {
		t.Errorf("写したロールが違う: %+v", r)
	}

	if len(g.VoiceStates) != 1 {
		t.Fatalf("ボイス状態の数: got %d, want 1", len(g.VoiceStates))
	}
	if vs := g.VoiceStates[0]; vs.GuildID != guildID || vs.ChannelID != "c1" || vs.UserID != "u1" {
		t.Errorf("写したボイス状態が違う: %+v", vs)
	}

	ch, err := c.CachedChannel("c1")
	if err != nil {
		t.Fatal(err)
	}
	if ch.ID != "c1" || ch.GuildID != guildID || ch.Name != "ロビー" || ch.Type != discordgo.ChannelTypeGuildVoice {
		t.Errorf("CachedChannel が写したフィールドが違う: %+v", ch)
	}
}

// discordgo の State の更新と、CachedGuild の読み取りを同時に走らせる。
// 読み取りが State の外の共有の値を見ると -race が検出する。接続はしない。
func TestCachedGuildConcurrentWithVoiceUpdate(t *testing.T) {
	const guildID = "g1"
	const rounds = 200

	s, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	if !s.State.TrackVoice {
		t.Fatal("State.TrackVoice が false (ボイス状態を追えない)")
	}
	if err := s.State.GuildAdd(&discordgo.Guild{
		ID:          guildID,
		VoiceStates: []*discordgo.VoiceState{{GuildID: guildID, ChannelID: "c1", UserID: "u0"}},
	}); err != nil {
		t.Fatal(err)
	}

	channels := []string{"c1", "c2", ""}
	users := []string{"u0", "u1", "u2"}
	c := NewSessionClient(s)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			vs := &discordgo.VoiceState{GuildID: guildID, ChannelID: channels[i%len(channels)], UserID: users[i%len(users)]}
			if err := s.State.OnInterface(s, &discordgo.VoiceStateUpdate{VoiceState: vs}); err != nil {
				t.Errorf("ボイス状態の更新に失敗: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			g, err := c.CachedGuild(guildID)
			if err != nil {
				t.Errorf("CachedGuild に失敗: %v", err)
				return
			}
			for _, vs := range g.VoiceStates {
				if vs.UserID == "" {
					t.Errorf("空のユーザー ID のボイス状態があった")
				}
			}
		}
	}()
	wg.Wait()
}
