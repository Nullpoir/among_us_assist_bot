// Package ecsservice は bot と起動用 Lambda が使う ECS サービスの操作をまとめる。
// 操作するのは desiredCount の読み書きと、その元になるタスク数の取得だけ。
package ecsservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
)

// API は ECS の操作のうち、この package が使う 2 つ。*ecs.Client が満たす。テストで差し替える。
type API interface {
	DescribeServices(ctx context.Context, params *ecs.DescribeServicesInput, optFns ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error)
	UpdateService(ctx context.Context, params *ecs.UpdateServiceInput, optFns ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error)
}

var _ API = (*ecs.Client)(nil)

// Counts はサービスのタスク数。desiredCount が希望の数、running と pending が今の数。
type Counts struct {
	Desired, Running, Pending int32
}

// Service は 1 つの ECS サービスを操作する。
type Service struct {
	api     API
	cluster string
	name    string
}

// New は api を使う Service を作る。
func New(api API, cluster, name string) *Service {
	return &Service{api: api, cluster: cluster, name: name}
}

// NewFromDefaultConfig は SDK の既定の取得元 (環境変数、ECS ではタスクロール、Lambda では実行ロール) から
// リージョンと認証情報を読んで Service を作る。
func NewFromDefaultConfig(ctx context.Context, cluster, name string) (*Service, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("AWS の設定の読み込みに失敗: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("AWS のリージョンが未設定です (AWS_REGION)")
	}
	return New(ecs.NewFromConfig(cfg), cluster, name), nil
}

// Counts はサービスのタスク数を返す。
// 取得できない場合 (Failures が返る、サービスが 0 件) はエラーにする。
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	out, err := s.api.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(s.cluster),
		Services: []string{s.name},
	})
	if err != nil {
		return Counts{}, fmt.Errorf("ECS サービスの取得失敗: %w", err)
	}
	if len(out.Failures) > 0 {
		f := out.Failures[0]
		return Counts{}, fmt.Errorf("ECS サービスの取得で失敗: arn=%s reason=%s", aws.ToString(f.Arn), aws.ToString(f.Reason))
	}
	if len(out.Services) == 0 {
		return Counts{}, errors.New("ECS サービスが見つかりません")
	}
	sv := out.Services[0]
	return Counts{Desired: sv.DesiredCount, Running: sv.RunningCount, Pending: sv.PendingCount}, nil
}

// SetDesiredCount はサービスの desiredCount を n にする。
func (s *Service) SetDesiredCount(ctx context.Context, n int32) error {
	_, err := s.api.UpdateService(ctx, &ecs.UpdateServiceInput{
		Cluster:      aws.String(s.cluster),
		Service:      aws.String(s.name),
		DesiredCount: aws.Int32(n),
	})
	if err != nil {
		return fmt.Errorf("ECS サービスの desiredCount の変更失敗: %w", err)
	}
	return nil
}

// Stop は desiredCount を 0 にする。bot の自動停止 (autostop.Stopper) が使う。
func (s *Service) Stop(ctx context.Context) error {
	return s.SetDesiredCount(ctx, 0)
}
