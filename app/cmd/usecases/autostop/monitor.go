// Package autostop は bot の自動停止を担う。
// 起動から 6 時間ごとに継続確認を出し、ロビー VC と会議 VC が 30 分無人なら停止する。
// 停止は ECS サービスの desiredCount を 0 にして行う。
package autostop

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"among_us_assist_bot/cmd/utils"
	"among_us_assist_bot/configs"
)

const (
	TickInterval    = 30 * time.Second // 判定の間隔
	CheckInterval   = 6 * time.Hour    // 継続確認の間隔
	AnswerTimeout   = 5 * time.Minute  // 継続確認への応答の期限
	EmptyTimeout    = 30 * time.Minute // ロビー VC と会議 VC の無人が続く時間
	stopCallTimeout = 10 * time.Second // UpdateService 1 回の待ち時間
)

// 操作 ch に出す文言。/boot-hiyori の文言は boot_handle にある。
const (
	msgCheck          = "起動から %d 時間経ちました。続けますか? 5 分以内に y か n で答えてください。"
	msgContinue       = "続けます。"
	msgStopAnsweredNo = "n の回答があったため停止します。/boot-hiyori で再び起動できます。"
	msgStopNoAnswer   = "継続確認に 5 分間応答が無かったため停止します。/boot-hiyori で再び起動できます。"
	msgStopVCEmpty    = "ロビー VC と会議 VC が 30 分間無人だったため停止します。/boot-hiyori で再び起動できます。"
)

// Clock は現在時刻を返す。テストで差し替える。
type Clock interface {
	Now() time.Time
}

// SystemClock は time.Now を使う Clock。
type SystemClock struct{}

// Now は現在時刻を返す。
func (SystemClock) Now() time.Time { return time.Now() }

// Stopper は bot を停止させる。本番は ecsservice.Service が満たす。
type Stopper interface {
	Stop(ctx context.Context) error
}

// Reason は停止の理由。reasonNone は停止しない状態を表す。
type Reason int

const (
	reasonNone Reason = iota
	ReasonAnsweredNo
	ReasonNoAnswer
	ReasonVCEmpty
)

// notice は操作 ch に出す停止の通知を返す。停止しない理由では空文字を返す。
func (r Reason) notice() string {
	switch r {
	case ReasonAnsweredNo:
		return msgStopAnsweredNo
	case ReasonNoAnswer:
		return msgStopNoAnswer
	case ReasonVCEmpty:
		return msgStopVCEmpty
	}
	return ""
}

// label はログに出す停止の理由を返す。
func (r Reason) label() string {
	switch r {
	case ReasonAnsweredNo:
		return "n の回答"
	case ReasonNoAnswer:
		return "継続確認への応答なし"
	case ReasonVCEmpty:
		return "VC の無人"
	}
	return ""
}

// Config は Monitor の依存。
type Config struct {
	Discord utils.DiscordClient
	Stopper Stopper
	Clock   Clock
}

// Monitor は自動停止の状態を持つ。状態はプロセス内にだけ置き、再起動すると最初から数え直す。
// 状態は mu で守る。Step は Run の goroutine だけが呼ぶ。Answer は Discord のハンドラの goroutine から呼ばれる。
type Monitor struct {
	mu      sync.Mutex
	dc      utils.DiscordClient
	stopper Stopper
	clock   Clock

	startedAt  time.Time // 起動の時刻。継続確認の時間の表示に使う。停止の後は、停止の時刻に戻す
	nextCheck  time.Time // 次に継続確認を出す時刻
	deadline   time.Time // 継続確認への応答の期限。確認待ちでないときはゼロ
	emptySince time.Time // ロビー VC と会議 VC が無人になった時刻。人がいるときはゼロ
	reason     Reason    // 停止の理由。停止に成功すると、起動直後と同じ reasonNone に戻る
	notified   bool      // 停止の通知を出したか

	wake chan struct{} // Answer が Run を起こす合図 (容量 1)
}

// New は起動の時刻を今として Monitor を作る。起動の時点から 30 分の無人を数える。
func New(cfg Config) *Monitor {
	m := &Monitor{
		dc:      cfg.Discord,
		stopper: cfg.Stopper,
		clock:   cfg.Clock,
		wake:    make(chan struct{}, 1),
	}
	m.restartLocked(cfg.Clock.Now())
	return m
}

// restartLocked は状態を起動の直後と同じに戻す。起動の時刻は now にし、無人の計時は now から数える。
// 確認待ちと停止の理由は無し。呼び出し側はロックを持つこと (New は、まだ誰も使っていないため例外)。
func (m *Monitor) restartLocked(now time.Time) {
	m.startedAt = now
	m.nextCheck = now.Add(CheckInterval)
	m.deadline = time.Time{}
	m.emptySince = now
	m.reason = reasonNone
	m.notified = false
}

// Run は ticks と Answer の合図ごとに Step を呼ぶ。ctx が取り消されたら戻る。
// 停止に成功しても戻らない。ECS が SIGTERM を送って ctx が取り消されたときだけ戻る。
func (m *Monitor) Run(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			m.Step(ctx)
		case <-m.wake:
			m.Step(ctx)
		}
	}
}

// Step は判定と実行を 1 回行う。Run の goroutine だけが呼ぶ。
func (m *Monitor) Step(ctx context.Context) {
	people, countErr := countPeople(m.dc)
	if countErr != nil {
		log.Printf("自動停止: サーバー情報の取得失敗。この回は無人の判定をしません: %v", countErr)
	}

	m.mu.Lock()
	now := m.clock.Now()
	ask, hours := false, 0
	if m.reason == reasonNone {
		if !m.deadline.IsZero() && !now.Before(m.deadline) {
			m.reason = ReasonNoAnswer
		} else if countErr == nil {
			m.judgeEmpty(now, people)
		}
		if m.reason == reasonNone && m.deadline.IsZero() && !now.Before(m.nextCheck) {
			ask = true
			hours = int(m.nextCheck.Sub(m.startedAt) / time.Hour)
			m.deadline = now.Add(AnswerTimeout)
			m.nextCheck = m.nextCheck.Add(CheckInterval)
		}
	}
	reason := m.reason
	notify := reason != reasonNone && !m.notified
	if notify {
		m.notified = true
	}
	m.mu.Unlock()

	if ask {
		m.broadcast(fmt.Sprintf(msgCheck, hours))
	}
	if reason == reasonNone {
		return
	}
	if notify {
		m.broadcast(reason.notice())
	}
	m.stop(ctx, reason)
}

// judgeEmpty は無人の計時を進め、EmptyTimeout を超えたら停止の理由を決める。呼び出し側はロックを持つこと。
func (m *Monitor) judgeEmpty(now time.Time, people int) {
	if people > 0 {
		m.emptySince = time.Time{}
		return
	}
	if m.emptySince.IsZero() {
		m.emptySince = now
	}
	if now.Sub(m.emptySince) >= EmptyTimeout {
		m.reason = ReasonVCEmpty
	}
}

// stop は ECS サービスの desiredCount を 0 にする。失敗したらログに出し、次の Step で再試行する。
// 成功しても判定は止めず、状態を起動の直後に戻す (処理設計書 5.8)。
func (m *Monitor) stop(ctx context.Context, reason Reason) {
	sctx, cancel := context.WithTimeout(ctx, stopCallTimeout)
	defer cancel()
	if err := m.stopper.Stop(sctx); err != nil {
		log.Printf("自動停止: desiredCount を 0 にできませんでした。次の判定で再試行します: %v", err)
		return
	}
	m.mu.Lock()
	m.restartLocked(m.clock.Now())
	m.mu.Unlock()
	log.Printf("ECS サービスの desiredCount を 0 にしました (理由: %s)。判定は続けます", reason.label())
}

// Answer は操作 ch からの y (yes) か n への応答を受ける。確認待ちでない、または期限後の応答は無視する。
func (m *Monitor) Answer(channelID string, yes bool) {
	m.mu.Lock()
	now := m.clock.Now()
	if m.reason != reasonNone || m.deadline.IsZero() || !now.Before(m.deadline) {
		m.mu.Unlock()
		return
	}
	if yes {
		m.deadline = time.Time{}
		m.mu.Unlock()
		if err := m.dc.ChannelMessageSend(channelID, msgContinue); err != nil {
			log.Printf("継続の応答の送信失敗 (ch %s): %v", channelID, err)
		}
		return
	}
	m.reason = ReasonAnsweredNo
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// broadcast は bot が入っている全サーバーの操作 ch に content を送る。
// 1 つのサーバーの失敗はログに出し、次のサーバーへ進む。
func (m *Monitor) broadcast(content string) {
	for _, gid := range m.dc.CachedGuildIDs() {
		chID, err := utils.ChannelIDFromName(m.dc, gid, configs.ControlTextChannel)
		if err != nil {
			log.Printf("自動停止: 操作 ch の解決失敗 (サーバー %s): %v", gid, err)
			continue
		}
		if err := m.dc.ChannelMessageSend(chID, content); err != nil {
			log.Printf("自動停止: 通知の送信失敗 (ch %s): %v", chID, err)
		}
	}
}

// countPeople はロビー VC と会議 VC にいる人数を、全サーバーで数える。
// メンバー情報の bot フラグ (User.Bot) が true の人は数えない。フラグを確かめられない人 (Member が nil) は人として数える。
// キャッシュだけを読み、REST は呼ばない。
func countPeople(c utils.DiscordClient) (int, error) {
	total := 0
	for _, gid := range c.CachedGuildIDs() {
		g, err := c.CachedGuild(gid)
		if err != nil {
			return 0, fmt.Errorf("サーバー %s の取得失敗: %w", gid, err)
		}
		names := make(map[string]string, len(g.Channels))
		for _, ch := range g.Channels {
			names[ch.ID] = ch.Name
		}
		for _, vs := range g.VoiceStates {
			name, ok := names[vs.ChannelID]
			if !ok || (name != configs.LobbyVC && name != configs.MeetingVC) {
				continue
			}
			if vs.Member != nil && vs.Member.User != nil && vs.Member.User.Bot {
				continue
			}
			total++
		}
	}
	return total, nil
}
