// Package boot_handle は /boot-hiyori を受ける起動用 Lambda の処理をまとめる。
// Lambda は Discord の Interactions を Function URL で受け、署名を検証してから応答する。
package boot_handle

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"among_us_assist_bot/cmd/utils/ecsservice"

	"github.com/aws/aws-lambda-go/events"
	"github.com/bwmarrin/discordgo"
)

const (
	// CommandName は登録するスラッシュコマンドの名前
	CommandName = "boot-hiyori"

	msgBooting     = "起動します。1 分ほどお待ちください。"          // T6
	msgAlreadyUp   = "起動済みです。"                      // T7
	msgStarting    = "起動中です。"                       // T8
	msgFailed      = "起動に失敗しました。時間をおいてもう一度試してください。" // T9
	msgDescription = "Among Us 進行補助 bot を起動します。"    // T10
)

// ecsTimeout は ECS の呼び出しの上限。Discord の応答期限 (3 秒) から余裕を取った値。テストで差し替える。
var ecsTimeout = 2 * time.Second

// maxSignatureSkew は署名の時刻 (X-Signature-Timestamp) と今の時刻の差の上限。
// 盗み見た正規の要求を後から送り直す再送を、この時間の外では受け付けない。
const maxSignatureSkew = 5 * time.Minute

// ServiceController は boot が使う ECS の操作。*ecsservice.Service が満たす。
type ServiceController interface {
	Counts(ctx context.Context) (ecsservice.Counts, error)
	SetDesiredCount(ctx context.Context, n int32) error
}

// Handler は Function URL の 1 回の呼び出しを処理する。
type Handler struct {
	PublicKey ed25519.PublicKey
	Service   ServiceController
	// Now は署名の時刻と比べる今の時刻を返す。nil なら time.Now を使う。テストで差し替える。
	Now func() time.Time
}

// Command は /boot-hiyori の定義を返す。全員が使え、サーバー内だけで使える。
func Command() *discordgo.ApplicationCommand {
	contexts := []discordgo.InteractionContextType{discordgo.InteractionContextGuild}
	return &discordgo.ApplicationCommand{
		Name:        CommandName,
		Type:        discordgo.ChatApplicationCommand,
		Description: msgDescription,
		Contexts:    &contexts,
		Options:     []*discordgo.ApplicationCommandOption{},
	}
}

// ParsePublicKey は Developer Portal の公開鍵 (16 進) を読む。
// ed25519.Verify は長さの違う鍵で panic するため、起動の時点で長さを確かめる。
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("公開鍵が 16 進ではありません: %w", err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("公開鍵の長さが %d バイトではありません", ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// Handle は Function URL の 1 回の呼び出しに応答する。
// 失敗は HTTP の状態コードで返すため、error は常に nil を返す。
func (h *Handler) Handle(ctx context.Context, req events.LambdaFunctionURLRequest) (events.LambdaFunctionURLResponse, error) {
	body := []byte(req.Body)
	if req.IsBase64Encoded {
		b, err := base64.StdEncoding.DecodeString(req.Body)
		if err != nil {
			log.Printf("本文の base64 の解読に失敗: %v", err)
			return textResponse(http.StatusBadRequest, "invalid request body"), nil
		}
		body = b
	}

	if err := h.verify(req.Headers, body); err != nil {
		log.Printf("署名の検証に失敗: %v", err)
		return textResponse(http.StatusUnauthorized, "invalid request signature"), nil
	}

	var in discordgo.Interaction
	if err := json.Unmarshal(body, &in); err != nil {
		log.Printf("本文の JSON の解読に失敗: %v", err)
		return textResponse(http.StatusBadRequest, "invalid request body"), nil
	}

	switch in.Type {
	case discordgo.InteractionPing:
		return jsonResponse(discordgo.InteractionResponse{Type: discordgo.InteractionResponsePong})
	case discordgo.InteractionApplicationCommand:
		if in.ApplicationCommandData().Name == CommandName {
			return jsonResponse(discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{Content: h.boot(ctx)},
			})
		}
	}
	log.Printf("知らない種類の interaction: type=%d", in.Type)
	return textResponse(http.StatusBadRequest, "unknown interaction"), nil
}

// verify は Discord の Ed25519 署名を検証し、続けて署名の時刻が古すぎないかを確かめる。
// discordgo.VerifyInteraction は署名だけを見て、時刻の新しさは見ないため、ここで確かめる。
// ヘッダーは Function URL が小文字で渡すが、Header.Set が正規化するため大小を問わない。
func (h *Handler) verify(headers map[string]string, body []byte) error {
	if len(h.PublicKey) != ed25519.PublicKeySize {
		return errors.New("公開鍵の長さが不正")
	}
	r, err := http.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("要求の組み立てに失敗: %w", err)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	if !discordgo.VerifyInteraction(r, h.PublicKey) {
		return errors.New("署名が一致しない")
	}

	// 署名が通ったので、時刻の値は Discord が付けたものである。
	ts := r.Header.Get("X-Signature-Timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("署名の時刻が整数ではない: %q", ts)
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	skew := now().Sub(time.Unix(sec, 0))
	if skew > maxSignatureSkew || skew < -maxSignatureSkew {
		return fmt.Errorf("署名の時刻が今と %v ずれている (上限 %v)", skew.Round(time.Second), maxSignatureSkew)
	}
	return nil
}

// boot は ECS の desiredCount を見て、応答の文言を返す。
func (h *Handler) boot(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, ecsTimeout)
	defer cancel()

	c, err := h.Service.Counts(ctx)
	if err != nil {
		log.Printf("ECS サービスの取得に失敗: %v", err)
		return msgFailed
	}
	if c.Desired >= 1 && c.Running >= 1 {
		return msgAlreadyUp
	}
	if c.Desired >= 1 {
		return msgStarting
	}

	if err := h.Service.SetDesiredCount(ctx, 1); err != nil {
		log.Printf("ECS サービスの desiredCount の変更に失敗: %v", err)
		return msgFailed
	}
	log.Println("ECS サービスの desiredCount を 1 にしました")
	return msgBooting
}

func textResponse(status int, text string) events.LambdaFunctionURLResponse {
	return events.LambdaFunctionURLResponse{
		StatusCode: status,
		Headers:    map[string]string{"Content-Type": "text/plain; charset=utf-8"},
		Body:       text,
	}
}

func jsonResponse(v discordgo.InteractionResponse) (events.LambdaFunctionURLResponse, error) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("応答の JSON の作成に失敗: %v", err)
		return textResponse(http.StatusInternalServerError, "internal error"), nil
	}
	return events.LambdaFunctionURLResponse{
		StatusCode: http.StatusOK,
		Headers:    map[string]string{"Content-Type": "application/json"},
		Body:       string(b),
	}, nil
}
