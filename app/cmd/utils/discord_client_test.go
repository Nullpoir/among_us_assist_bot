package utils

import (
	"sync"
	"testing"

	"github.com/bwmarrin/discordgo"
)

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
