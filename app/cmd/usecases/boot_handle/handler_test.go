package boot_handle

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"among_us_assist_bot/cmd/utils/ecsservice"

	"github.com/aws/aws-lambda-go/events"
	"github.com/bwmarrin/discordgo"
)

// fakeService は ServiceController の fake。返す値と呼び出しを記録する。
type fakeService struct {
	counts    ecsservice.Counts
	countsErr error
	setErr    error

	countCalls int
	setCalls   []int32
}

func (f *fakeService) Counts(ctx context.Context) (ecsservice.Counts, error) {
	f.countCalls++
	return f.counts, f.countsErr
}

func (f *fakeService) SetDesiredCount(ctx context.Context, n int32) error {
	f.setCalls = append(f.setCalls, n)
	return f.setErr
}

const (
	pingBody    = `{"id":"1","application_id":"2","type":1,"token":"t","version":1}`
	bootBody    = `{"id":"1","application_id":"2","type":2,"data":{"id":"3","name":"boot-hiyori","type":1},"token":"t","version":1}`
	otherBody   = `{"id":"1","application_id":"2","type":2,"data":{"id":"3","name":"other","type":1},"token":"t","version":1}`
	brokenBody  = `{"id":`
	testTimeTag = "1700000000"
)

// testNow は testTimeTag と同じ時刻。テストの Handler はこの時刻を今として署名の時刻と比べる。
var testNow = time.Unix(1700000000, 0)

// signed は Discord と同じ規則 (timestamp + body の Ed25519 署名) で署名した要求を作る。
func signed(t *testing.T, priv ed25519.PrivateKey, body string, headerNames [2]string) events.LambdaFunctionURLRequest {
	t.Helper()
	return signedAt(t, priv, body, headerNames, testTimeTag)
}

// signedAt は timestamp を指定して署名した要求を作る。
func signedAt(t *testing.T, priv ed25519.PrivateKey, body string, headerNames [2]string, timestamp string) events.LambdaFunctionURLRequest {
	t.Helper()
	sig := hex.EncodeToString(ed25519.Sign(priv, []byte(timestamp+body)))
	return events.LambdaFunctionURLRequest{
		Body: body,
		Headers: map[string]string{
			headerNames[0]: sig,
			headerNames[1]: timestamp,
		},
	}
}

var lowerHeaders = [2]string{"x-signature-ed25519", "x-signature-timestamp"}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func newHandler(t *testing.T, svc ServiceController) (*Handler, ed25519.PrivateKey) {
	t.Helper()
	pub, priv := newKey(t)
	return &Handler{PublicKey: pub, Service: svc, Now: func() time.Time { return testNow }}, priv
}

// content は応答の JSON から message の本文を取り出す。
func content(t *testing.T, resp events.LambdaFunctionURLResponse) string {
	t.Helper()
	var got discordgo.InteractionResponse
	if err := json.Unmarshal([]byte(resp.Body), &got); err != nil {
		t.Fatalf("応答の JSON が読めない: %v (%s)", err, resp.Body)
	}
	if got.Type != discordgo.InteractionResponseChannelMessageWithSource || got.Data == nil {
		t.Fatalf("応答の種類が違う: %+v", got)
	}
	return got.Data.Content
}

func mustHandle(t *testing.T, h *Handler, req events.LambdaFunctionURLRequest) events.LambdaFunctionURLResponse {
	t.Helper()
	resp, err := h.Handle(context.Background(), req)
	if err != nil {
		t.Fatalf("Handle が error を返した: %v", err)
	}
	return resp
}

func TestHandleRejectsMissingSignature(t *testing.T) {
	svc := &fakeService{}
	h, _ := newHandler(t, svc)

	resp := mustHandle(t, h, events.LambdaFunctionURLRequest{Body: bootBody})

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, 401 を期待", resp.StatusCode)
	}
	if svc.countCalls != 0 || len(svc.setCalls) != 0 {
		t.Fatalf("署名が無いのに ECS を呼んだ: counts=%d set=%v", svc.countCalls, svc.setCalls)
	}
}

func TestHandleRejectsMissingTimestamp(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)
	req := signed(t, priv, bootBody, lowerHeaders)
	delete(req.Headers, lowerHeaders[1]) // 署名はあるが timestamp が無い

	resp := mustHandle(t, h, req)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, 401 を期待", resp.StatusCode)
	}
	if svc.countCalls != 0 {
		t.Fatal("timestamp が無いのに ECS を呼んだ")
	}
}

func TestHandleRejectsSignatureFromOtherKey(t *testing.T) {
	svc := &fakeService{}
	h, _ := newHandler(t, svc)
	_, otherPriv := newKey(t)

	resp := mustHandle(t, h, signed(t, otherPriv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, 401 を期待", resp.StatusCode)
	}
	if svc.countCalls != 0 || len(svc.setCalls) != 0 {
		t.Fatal("別の鍵の署名で ECS を呼んだ")
	}
}

func TestHandleRejectsTamperedBody(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)
	req := signed(t, priv, pingBody, lowerHeaders)
	req.Body = bootBody // 署名したあとで本文を差し替える

	resp := mustHandle(t, h, req)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, 401 を期待", resp.StatusCode)
	}
}

// unixTag は testNow から d ずらした時刻を X-Signature-Timestamp の形 (Unix 秒) で返す。
func unixTag(d time.Duration) string {
	return strconv.FormatInt(testNow.Add(d).Unix(), 10)
}

func TestHandleSignatureTimestampWindow(t *testing.T) {
	tests := []struct {
		name       string
		timestamp  string
		wantStatus int
	}{
		{"5 分前は受け付ける", unixTag(-maxSignatureSkew), http.StatusOK},
		{"5 分後は受け付ける", unixTag(maxSignatureSkew), http.StatusOK},
		{"5 分 1 秒前は拒否する", unixTag(-maxSignatureSkew - time.Second), http.StatusUnauthorized},
		{"5 分 1 秒後は拒否する", unixTag(maxSignatureSkew + time.Second), http.StatusUnauthorized},
		{"1 日前は拒否する", unixTag(-24 * time.Hour), http.StatusUnauthorized},
		{"整数でない時刻は拒否する", "not-a-number", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeService{counts: ecsservice.Counts{Desired: 0}}
			h, priv := newHandler(t, svc)

			resp := mustHandle(t, h, signedAt(t, priv, bootBody, lowerHeaders, tt.timestamp))

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, %d を期待", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK && (svc.countCalls != 0 || len(svc.setCalls) != 0) {
				t.Fatalf("拒否したのに ECS を呼んだ: counts=%d set=%v", svc.countCalls, svc.setCalls)
			}
		})
	}
}

func TestHandleUsesTimeNowWhenNowIsNil(t *testing.T) {
	svc := &fakeService{}
	pub, priv := newKey(t)
	h := &Handler{PublicKey: pub, Service: svc}

	// testTimeTag は 2023 年の時刻のため、実際の今と比べると古すぎて拒否される
	resp := mustHandle(t, h, signed(t, priv, pingBody, lowerHeaders))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("古い時刻で status = %d, 401 を期待", resp.StatusCode)
	}

	now := strconv.FormatInt(time.Now().Unix(), 10)
	resp = mustHandle(t, h, signedAt(t, priv, pingBody, lowerHeaders, now))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("今の時刻で status = %d, 200 を期待", resp.StatusCode)
	}
}

func TestHandlePingReturnsPong(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, pingBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if resp.Body != `{"type":1}` {
		t.Fatalf("body = %s, {\"type\":1} を期待", resp.Body)
	}
	if svc.countCalls != 0 || len(svc.setCalls) != 0 {
		t.Fatal("PING で ECS を呼んだ")
	}
}

func TestHandleBootStartsWhenDesiredIsZero(t *testing.T) {
	svc := &fakeService{counts: ecsservice.Counts{Desired: 0, Running: 0}}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if len(svc.setCalls) != 1 || svc.setCalls[0] != 1 {
		t.Fatalf("SetDesiredCount の呼び出し = %v, [1] を期待", svc.setCalls)
	}
	if got := content(t, resp); got != msgBooting {
		t.Fatalf("content = %q, %q を期待", got, msgBooting)
	}
}

func TestHandleBootSaysAlreadyUpWhenRunning(t *testing.T) {
	svc := &fakeService{counts: ecsservice.Counts{Desired: 1, Running: 1}}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if got := content(t, resp); got != msgAlreadyUp {
		t.Fatalf("content = %q, %q を期待", got, msgAlreadyUp)
	}
	if len(svc.setCalls) != 0 {
		t.Fatalf("起動済みなのに SetDesiredCount を呼んだ: %v", svc.setCalls)
	}
}

func TestHandleBootSaysStartingWhenNotRunningYet(t *testing.T) {
	svc := &fakeService{counts: ecsservice.Counts{Desired: 1, Running: 0, Pending: 1}}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if got := content(t, resp); got != msgStarting {
		t.Fatalf("content = %q, %q を期待", got, msgStarting)
	}
	if len(svc.setCalls) != 0 {
		t.Fatalf("起動中なのに SetDesiredCount を呼んだ: %v", svc.setCalls)
	}
}

func TestHandleBootFailsWhenCountsFails(t *testing.T) {
	svc := &fakeService{countsErr: errors.New("取得失敗")}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if got := content(t, resp); got != msgFailed {
		t.Fatalf("content = %q, %q を期待", got, msgFailed)
	}
	if len(svc.setCalls) != 0 {
		t.Fatal("取得に失敗したのに SetDesiredCount を呼んだ")
	}
}

func TestHandleBootFailsWhenSetDesiredCountFails(t *testing.T) {
	svc := &fakeService{counts: ecsservice.Counts{Desired: 0}, setErr: errors.New("更新失敗")}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if got := content(t, resp); got != msgFailed {
		t.Fatalf("content = %q, %q を期待", got, msgFailed)
	}
}

// deadlineService は Counts で受けた ctx の期限を記録し、すぐに戻る。
type deadlineService struct {
	deadline    time.Time
	hasDeadline bool
}

func (d *deadlineService) Counts(ctx context.Context) (ecsservice.Counts, error) {
	d.deadline, d.hasDeadline = ctx.Deadline()
	return ecsservice.Counts{Desired: 1, Running: 1}, nil
}

func (d *deadlineService) SetDesiredCount(ctx context.Context, n int32) error {
	return nil
}

// blockingService は Counts を ctx が切れるまで戻さない。ECS が遅い場合を模す。
type blockingService struct{}

func (blockingService) Counts(ctx context.Context) (ecsservice.Counts, error) {
	<-ctx.Done()
	return ecsservice.Counts{}, ctx.Err()
}

func (blockingService) SetDesiredCount(ctx context.Context, n int32) error {
	return nil
}

func TestBootGivesECSATwoSecondDeadline(t *testing.T) {
	svc := &deadlineService{}
	h, priv := newHandler(t, svc)
	before := time.Now()

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if !svc.hasDeadline {
		t.Fatal("ECS に渡した ctx に期限が無い")
	}
	if got := svc.deadline.Sub(before); got < ecsTimeout || got > ecsTimeout+time.Second {
		t.Fatalf("期限までの時間 = %v, %v 前後を期待", got, ecsTimeout)
	}
	if ecsTimeout != 2*time.Second {
		t.Fatalf("ecsTimeout = %v, 2 秒を期待 (Discord の応答期限 3 秒から余裕を取った値)", ecsTimeout)
	}
}

func TestBootFailsWhenECSRunsPastTimeout(t *testing.T) {
	saved := ecsTimeout
	ecsTimeout = 20 * time.Millisecond
	t.Cleanup(func() { ecsTimeout = saved })
	h, priv := newHandler(t, blockingService{})

	resp := mustHandle(t, h, signed(t, priv, bootBody, lowerHeaders))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待", resp.StatusCode)
	}
	if got := content(t, resp); got != msgFailed {
		t.Fatalf("content = %q, 期限切れで %q を期待", got, msgFailed)
	}
}

func TestHandleAcceptsBase64Body(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)
	req := signed(t, priv, pingBody, lowerHeaders)
	req.Body = base64.StdEncoding.EncodeToString([]byte(pingBody))
	req.IsBase64Encoded = true

	resp := mustHandle(t, h, req)

	if resp.StatusCode != http.StatusOK || resp.Body != `{"type":1}` {
		t.Fatalf("status = %d, body = %s。PONG を期待", resp.StatusCode, resp.Body)
	}
}

func TestHandleVerifiesBase64BodyBySignedBytes(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)
	// 署名は解読後の本文に対して作る。base64 のままの文字列に署名しても通らない
	req := signed(t, priv, pingBody, lowerHeaders)
	req.Body = base64.StdEncoding.EncodeToString([]byte(pingBody))
	req.IsBase64Encoded = false

	resp := mustHandle(t, h, req)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, 401 を期待 (base64 のままの本文は署名と合わない)", resp.StatusCode)
	}
}

func TestHandleRejectsInvalidBase64(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)
	req := signed(t, priv, pingBody, lowerHeaders)
	req.Body = "!!!not-base64!!!"
	req.IsBase64Encoded = true

	resp := mustHandle(t, h, req)

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, 400 を期待", resp.StatusCode)
	}
}

func TestHandleAcceptsMixedCaseHeaderNames(t *testing.T) {
	svc := &fakeService{counts: ecsservice.Counts{Desired: 1, Running: 1}}
	h, priv := newHandler(t, svc)
	mixed := [2]string{"X-Signature-Ed25519", "X-Signature-Timestamp"}

	resp := mustHandle(t, h, signed(t, priv, bootBody, mixed))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, 200 を期待 (ヘッダー名の大文字混じり)", resp.StatusCode)
	}
	if got := content(t, resp); got != msgAlreadyUp {
		t.Fatalf("content = %q, %q を期待", got, msgAlreadyUp)
	}
}

func TestHandleRejectsOtherCommandName(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, otherBody, lowerHeaders))

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, 400 を期待", resp.StatusCode)
	}
	if svc.countCalls != 0 {
		t.Fatal("別のコマンドで ECS を呼んだ")
	}
}

func TestHandleRejectsBrokenJSON(t *testing.T) {
	svc := &fakeService{}
	h, priv := newHandler(t, svc)

	resp := mustHandle(t, h, signed(t, priv, brokenBody, lowerHeaders))

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, 400 を期待", resp.StatusCode)
	}
}

func TestParsePublicKey(t *testing.T) {
	pub, _ := newKey(t)
	valid := hex.EncodeToString(pub)

	got, err := ParsePublicKey(valid)
	if err != nil {
		t.Fatalf("正常な鍵でエラー: %v", err)
	}
	if string(got) != string(pub) {
		t.Fatal("読んだ鍵が元の鍵と違う")
	}

	if _, err := ParsePublicKey("zz"); err == nil {
		t.Error("16 進でない文字列でエラーにならなかった")
	}
	if _, err := ParsePublicKey("abcd"); err == nil {
		t.Error("長さの違う鍵でエラーにならなかった")
	}
	if _, err := ParsePublicKey(""); err == nil {
		t.Error("空の文字列でエラーにならなかった")
	}
}

func TestCommand(t *testing.T) {
	cmd := Command()

	if cmd.Name != "boot-hiyori" {
		t.Errorf("Name = %q", cmd.Name)
	}
	if cmd.Type != discordgo.ChatApplicationCommand {
		t.Errorf("Type = %d, ChatApplicationCommand を期待", cmd.Type)
	}
	if cmd.Contexts == nil || len(*cmd.Contexts) != 1 || (*cmd.Contexts)[0] != discordgo.InteractionContextGuild {
		t.Errorf("Contexts = %v, Guild だけを期待", cmd.Contexts)
	}
	if cmd.DefaultMemberPermissions != nil {
		t.Errorf("DefaultMemberPermissions を付けている: %d", *cmd.DefaultMemberPermissions)
	}
}
