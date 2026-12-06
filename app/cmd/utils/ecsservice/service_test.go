package ecsservice

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

const (
	testCluster = "c1"
	testService = "s1"
)

// fakeAPI は ECS の呼び出しを記録し、用意した戻り値とエラーを返す。
type fakeAPI struct {
	describeOut *ecs.DescribeServicesOutput
	describeErr error
	updateErr   error

	describeIn []*ecs.DescribeServicesInput
	updateIn   []*ecs.UpdateServiceInput
}

var _ API = (*fakeAPI)(nil)

func (f *fakeAPI) DescribeServices(_ context.Context, in *ecs.DescribeServicesInput, _ ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error) {
	f.describeIn = append(f.describeIn, in)
	if f.describeErr != nil {
		return nil, f.describeErr
	}
	return f.describeOut, nil
}

func (f *fakeAPI) UpdateService(_ context.Context, in *ecs.UpdateServiceInput, _ ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error) {
	f.updateIn = append(f.updateIn, in)
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	return &ecs.UpdateServiceOutput{}, nil
}

func TestCountsNormal(t *testing.T) {
	api := &fakeAPI{describeOut: &ecs.DescribeServicesOutput{
		Services: []types.Service{{DesiredCount: 1, RunningCount: 1, PendingCount: 2}},
	}}
	s := New(api, testCluster, testService)

	got, err := s.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (Counts{Desired: 1, Running: 1, Pending: 2}); got != want {
		t.Errorf("Counts: got %+v, want %+v", got, want)
	}
	if len(api.describeIn) != 1 {
		t.Fatalf("DescribeServices の呼び出し回数: got %d, want 1", len(api.describeIn))
	}
	in := api.describeIn[0]
	if aws.ToString(in.Cluster) != testCluster || len(in.Services) != 1 || in.Services[0] != testService {
		t.Errorf("DescribeServices の入力が違う: cluster=%q services=%v", aws.ToString(in.Cluster), in.Services)
	}
}

func TestCountsFailuresIsError(t *testing.T) {
	api := &fakeAPI{describeOut: &ecs.DescribeServicesOutput{
		Failures: []types.Failure{{Arn: aws.String("arn:x"), Reason: aws.String("MISSING")}},
	}}
	s := New(api, testCluster, testService)

	if _, err := s.Counts(context.Background()); err == nil {
		t.Fatal("Failures があるのにエラーにならなかった")
	}
}

func TestCountsNoServiceIsError(t *testing.T) {
	api := &fakeAPI{describeOut: &ecs.DescribeServicesOutput{}}
	s := New(api, testCluster, testService)

	if _, err := s.Counts(context.Background()); err == nil {
		t.Fatal("Services が 0 件なのにエラーにならなかった")
	}
}

func TestCountsAPIErrorIsWrapped(t *testing.T) {
	apiErr := errors.New("boom")
	api := &fakeAPI{describeErr: apiErr}
	s := New(api, testCluster, testService)

	_, err := s.Counts(context.Background())
	if !errors.Is(err, apiErr) {
		t.Errorf("API のエラーが包まれていない: %v", err)
	}
}

func TestSetDesiredCountPassesInput(t *testing.T) {
	api := &fakeAPI{}
	s := New(api, testCluster, testService)

	if err := s.SetDesiredCount(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if len(api.updateIn) != 1 {
		t.Fatalf("UpdateService の呼び出し回数: got %d, want 1", len(api.updateIn))
	}
	in := api.updateIn[0]
	if aws.ToString(in.Cluster) != testCluster || aws.ToString(in.Service) != testService {
		t.Errorf("UpdateService の入力が違う: cluster=%q service=%q", aws.ToString(in.Cluster), aws.ToString(in.Service))
	}
	if in.DesiredCount == nil || *in.DesiredCount != 3 {
		t.Errorf("DesiredCount: got %v, want 3", in.DesiredCount)
	}
}

func TestSetDesiredCountAPIErrorIsWrapped(t *testing.T) {
	apiErr := errors.New("boom")
	api := &fakeAPI{updateErr: apiErr}
	s := New(api, testCluster, testService)

	if err := s.SetDesiredCount(context.Background(), 1); !errors.Is(err, apiErr) {
		t.Errorf("API のエラーが包まれていない: %v", err)
	}
}

func TestStopSetsDesiredZero(t *testing.T) {
	api := &fakeAPI{}
	s := New(api, testCluster, testService)

	if err := s.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(api.updateIn) != 1 {
		t.Fatalf("UpdateService の呼び出し回数: got %d, want 1", len(api.updateIn))
	}
	if in := api.updateIn[0]; in.DesiredCount == nil || *in.DesiredCount != 0 {
		t.Errorf("Stop が渡した DesiredCount: got %v, want 0", in.DesiredCount)
	}
}
