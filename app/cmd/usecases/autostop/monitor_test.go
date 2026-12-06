package autostop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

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

// 2 つ目のサーバーの ID と、そのチャンネル ID
const (
	guild2    = "g2"
	g2Control = "g2-ctl"
	g2Lobby   = "g2-lobby"
	g2Meeting = "g2-meet"
)

var t0 = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

// fakeClock は手で進める時計。
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeStopper は Stop の呼び出し回数を数え、差し込んだエラーを返す。
type fakeStopper struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (s *fakeStopper) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.err
}

func (s *fakeStopper) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *fakeStopper) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// addGuild2 は 2 つ目のサーバーを入れる。操作 ch・ロビー・会議の 3 つを持つ。
func addGuild2(f *discordtest.Fake) {
	f.AddGuild(&discordgo.Guild{
		ID:      guild2,
		OwnerID: discordtest.UserOwner,
		Channels: []*discordgo.Channel{
			{ID: g2Control, GuildID: guild2, Name: discordtest.NameControl, Type: discordgo.ChannelTypeGuildText},
			{ID: g2Lobby, GuildID: guild2, Name: discordtest.NameLobby, Type: discordgo.ChannelTypeGuildVoice},
			{ID: g2Meeting, GuildID: guild2, Name: discordtest.NameMeeting, Type: discordgo.ChannelTypeGuildVoice},
		},
	})
}

// setup は 2 サーバーの fake と時計と停止を作り、Monitor を返す。
func setup(vs ...*discordgo.VoiceState) (*discordtest.Fake, *fakeClock, *fakeStopper, *Monitor) {
	f := discordtest.NewFixture(nil, vs...)
	addGuild2(f)
	clk := &fakeClock{now: t0}
	st := &fakeStopper{}
	return f, clk, st, New(Config{Discord: f, Stopper: st, Clock: clk})
}

// lobbyPlayer はロビーに 1 人いる状態。VC の無人で止まらないようにする。
func lobbyPlayer() *discordgo.VoiceState {
	return discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelLobby)
}

// sentTo は content を送った操作 ch の ID を、昇順に返す。
func sentTo(f *discordtest.Fake, content string) []string {
	var out []string
	for _, c := range f.CallsOf(discordtest.MethodChannelMessageSend) {
		if c.Content == content {
			out = append(out, c.ChannelID)
		}
	}
	slices.Sort(out)
	return out
}

// allSends は送った件数を返す。
func allSends(f *discordtest.Fake) int {
	return len(f.CallsOf(discordtest.MethodChannelMessageSend))
}

// waitFor は cond が真になるまで待つ。5 秒を超えたら失敗にする。
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("待ち時間を超えた: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

var (
	allControl = []string{discordtest.ChannelControl, g2Control}
	check6h    = fmt.Sprintf(msgCheck, 6)
)

// S1
func TestEmptyVCStopsAfter30Minutes(t *testing.T) {
	f, clk, st, mon := setup()

	clk.Advance(29*time.Minute + 59*time.Second)
	mon.Step(context.Background())
	if n := st.count(); n != 0 || allSends(f) != 0 {
		t.Fatalf("29 分 59 秒で止まった: stop %d, 送信 %d", n, allSends(f))
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if got := sentTo(f, msgStopVCEmpty); !slices.Equal(got, allControl) {
		t.Errorf("停止の通知の宛先: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S2
func TestLobbyPlayerLeavesThenStops(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(40 * time.Minute)
	mon.Step(context.Background())
	if st.count() != 0 {
		t.Fatal("人が居るのに止まった")
	}

	f.SetVoiceStates(discordtest.GuildID)
	mon.Step(context.Background())

	clk.Advance(29*time.Minute + 59*time.Second)
	mon.Step(context.Background())
	if st.count() != 0 {
		t.Fatal("退出直後の 30 分未満で止まった")
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S3
func TestBotOnlyCountsAsEmpty(t *testing.T) {
	f, clk, st, mon := setup(discordtest.BotInVoice("u-bot", discordtest.ChannelLobby))

	clk.Advance(EmptyTimeout)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
	if got := sentTo(f, msgStopVCEmpty); !slices.Equal(got, allControl) {
		t.Errorf("停止の通知の宛先: got %v, want %v", got, allControl)
	}
}

// S4
func TestPersonWithoutMemberCountsAsPerson(t *testing.T) {
	_, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(31 * time.Minute)
	mon.Step(context.Background())
	if n := st.count(); n != 0 {
		t.Errorf("Member の無い人が居るのに止まった: stop %d", n)
	}
}

// S5
func TestWorkChannelIsNotCounted(t *testing.T) {
	_, clk, st, mon := setup(discordtest.InVoice(discordtest.UserPlayer1, discordtest.ChannelWork))

	clk.Advance(EmptyTimeout)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S6
func TestCheckAfter6HoursOnAllGuilds(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	// 6 時間の 1 秒前 (5 時間 59 分 59 秒) では、継続確認は出ない
	clk.Advance(CheckInterval - time.Second)
	mon.Step(context.Background())
	if n := allSends(f); n != 0 {
		t.Fatalf("6 時間の手前で送信があった: %d", n)
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if got := sentTo(f, check6h); !slices.Equal(got, allControl) {
		t.Errorf("継続確認の宛先: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 0 {
		t.Errorf("継続確認の時点で止まった: stop %d", n)
	}
}

// S7
func TestAnsweredYesContinues(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(CheckInterval)
	mon.Step(context.Background())

	mon.Answer(discordtest.ChannelControl, true)
	if got := sentTo(f, msgContinue); !slices.Equal(got, []string{discordtest.ChannelControl}) {
		t.Errorf("T2 の宛先: got %v, want 操作 ch のみ", got)
	}

	clk.Advance(5 * time.Minute)
	mon.Step(context.Background())
	if n := st.count(); n != 0 {
		t.Fatalf("y の後に止まった: stop %d", n)
	}

	// 12 時間の 1 秒前 (11 時間 59 分 59 秒) では、継続確認は出ない
	clk.Advance(CheckInterval - 5*time.Minute - time.Second)
	mon.Step(context.Background())
	check12h := fmt.Sprintf(msgCheck, 12)
	if got := sentTo(f, check12h); len(got) != 0 {
		t.Fatalf("12 時間の手前で確認が出た: %v", got)
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if got := sentTo(f, check12h); !slices.Equal(got, allControl) {
		t.Errorf("12 時間の確認の宛先: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 0 {
		t.Errorf("12 時間の確認で止まった: stop %d", n)
	}
}

// S8
func TestAnsweredNoStops(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(CheckInterval)
	mon.Step(context.Background())

	mon.Answer(discordtest.ChannelControl, false)
	mon.Step(context.Background())
	if got := sentTo(f, msgStopAnsweredNo); !slices.Equal(got, allControl) {
		t.Errorf("停止の通知の宛先: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S9
func TestNoAnswerStopsAfter5Minutes(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(CheckInterval)
	mon.Step(context.Background())

	clk.Advance(AnswerTimeout - time.Second)
	mon.Step(context.Background())
	if n := st.count(); n != 0 {
		t.Fatalf("期限の前に止まった: stop %d", n)
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if got := sentTo(f, msgStopNoAnswer); !slices.Equal(got, allControl) {
		t.Errorf("停止の通知の宛先: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S10
func TestAnswersOutsideWindowAreIgnored(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	// 確認待ちでない y と n は何もしない
	mon.Answer(discordtest.ChannelControl, true)
	mon.Answer(discordtest.ChannelControl, false)
	mon.Step(context.Background())
	if allSends(f) != 0 || st.count() != 0 {
		t.Fatalf("確認待ちでない応答で動いた: 送信 %d, stop %d", allSends(f), st.count())
	}

	// 期限後の y は T2 を送らず、次の判定で T4 になる
	clk.Advance(CheckInterval)
	mon.Step(context.Background())
	clk.Advance(AnswerTimeout)
	mon.Answer(discordtest.ChannelControl, true)
	if got := sentTo(f, msgContinue); len(got) != 0 {
		t.Errorf("期限後の y に T2 が返った: %v", got)
	}
	mon.Step(context.Background())
	if got := sentTo(f, msgStopNoAnswer); !slices.Equal(got, allControl) {
		t.Errorf("期限後の y の後の通知: got %v, want %v", got, allControl)
	}
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
}

// S11
func TestStopFailureRetriesWithoutRenotice(t *testing.T) {
	f, clk, st, mon := setup()
	st.setErr(errors.New("boom"))

	clk.Advance(EmptyTimeout)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Fatalf("1 回目の Stop: got %d, want 1", n)
	}

	mon.Step(context.Background())
	if n := st.count(); n != 2 {
		t.Fatalf("再試行の Stop: got %d, want 2", n)
	}

	st.setErr(nil)
	mon.Step(context.Background())
	if n := st.count(); n != 3 {
		t.Fatalf("成功する Stop: got %d, want 3", n)
	}
	if got := sentTo(f, msgStopVCEmpty); !slices.Equal(got, allControl) {
		t.Errorf("通知は 1 回だけ全サーバーに出る: got %v, want %v", got, allControl)
	}
	if n := len(sentTo(f, msgStopVCEmpty)); n != 2 {
		t.Errorf("通知の件数: got %d, want 2 (サーバー数)", n)
	}
}

// S12
// 停止に成功しても判定は続き、状態は起動直後に戻る。desiredCount が 1 に戻った旧タスクも、同じ 30 分で再び止まる。
func TestStopThenDesiredCountBackToOneStopsAgain(t *testing.T) {
	f, clk, st, mon := setup()

	clk.Advance(EmptyTimeout)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Fatalf("1 回目の Stop: got %d, want 1", n)
	}
	before := allSends(f)

	// 停止の直後は、送信も停止もしない
	mon.Step(context.Background())
	if allSends(f) != before || st.count() != 1 {
		t.Fatalf("停止の直後に送信か停止があった: 送信 %d → %d, stop %d", before, allSends(f), st.count())
	}

	// 起動直後と同じく、無人の計時は停止の時刻から数え直す
	clk.Advance(EmptyTimeout - time.Second)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Fatalf("停止から 30 分未満で再び止まった: stop %d", n)
	}

	clk.Advance(time.Second)
	mon.Step(context.Background())
	if n := st.count(); n != 2 {
		t.Errorf("再び止めた Stop: got %d, want 2", n)
	}
	if got := sentTo(f, msgStopVCEmpty); len(got) != 2*len(allControl) {
		t.Errorf("停止の通知の件数: got %d, want %d (停止ごとにサーバー数)", len(got), 2*len(allControl))
	}
}

// 停止の後に判定を続けるため、確認待ちの応答は送られても無視される
func TestAnswerAfterStopIsIgnored(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(CheckInterval)
	mon.Step(context.Background())
	mon.Answer(discordtest.ChannelControl, false)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Fatalf("n の後の Stop: got %d, want 1", n)
	}
	before := allSends(f)

	mon.Answer(discordtest.ChannelControl, true)
	mon.Answer(discordtest.ChannelControl, false)
	mon.Step(context.Background())
	if allSends(f) != before || st.count() != 1 {
		t.Errorf("停止の後の応答で動いた: 送信 %d → %d, stop %d", before, allSends(f), st.count())
	}
}

// S13
func TestCachedGuildFailureSkipsEmptyJudgement(t *testing.T) {
	f, clk, st, mon := setup()
	f.FailOn(discordtest.MethodCachedGuild, "", errors.New("boom"))

	clk.Advance(EmptyTimeout + time.Minute)
	mon.Step(context.Background())
	if n := st.count(); n != 0 {
		t.Fatalf("サーバー情報が取れないのに止まった: stop %d", n)
	}

	// 取れるようになれば、同じ計時で止まる
	f.FailOn(discordtest.MethodCachedGuild, "", nil)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Errorf("回復後の Stop: got %d, want 1", n)
	}
}

// S14
func TestRunStepsOnTickAndWakeAndStopsOnCancel(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		mon.Run(ctx, ticks)
	}()

	// tick で Step が走り、6 時間の確認を出す
	clk.Advance(CheckInterval)
	ticks <- clk.Now()
	waitFor(t, "6 時間の確認", func() bool { return len(sentTo(f, check6h)) == len(allControl) })

	// n の回答で Run が起き、停止する
	mon.Answer(discordtest.ChannelControl, false)
	waitFor(t, "n の回答による停止", func() bool { return st.count() == 1 })

	// 停止に成功しても Run は戻らない
	select {
	case <-done:
		t.Fatal("停止の後に Run が戻った")
	default:
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ctx の取り消しで Run が戻らない")
	}
}

// S15
func TestConcurrentAnswersAndStepStopOnce(t *testing.T) {
	f, clk, st, mon := setup(lobbyPlayer())

	clk.Advance(CheckInterval)
	mon.Step(context.Background())

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mon.Answer(discordtest.ChannelControl, false)
		}()
	}
	stepDone := make(chan struct{})
	go func() {
		defer close(stepDone)
		for i := 0; i < 5; i++ {
			mon.Step(context.Background())
		}
	}()
	wg.Wait()
	<-stepDone

	// 最後の判定で必ず止まる (Answer の順番によらず)
	mon.Step(context.Background())
	if n := st.count(); n != 1 {
		t.Errorf("Stop の回数: got %d, want 1", n)
	}
	if got := sentTo(f, msgStopAnsweredNo); len(got) != len(allControl) {
		t.Errorf("停止の通知の件数: got %d, want %d (サーバー数)", len(got), len(allControl))
	}
}
