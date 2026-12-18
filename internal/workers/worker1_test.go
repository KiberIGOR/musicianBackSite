package workers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/mocks"
	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestRunWorker1(t *testing.T) {
	tests := []struct {
		name  string
		stop  bool
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "stops before the first pass",
			stop: true,
		},
		{
			name: "runs one pass and exits when the ticker is closed",
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicians(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newMusicianService(t, test.setup)
			stop, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.stop {
				cancel()
			}
			ticks := make(chan time.Time)
			close(ticks)
			RunWorker1(stop, context.Background(), svc, ticks)
		})
	}
}

func TestProcessMonthlyFees(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	now := time.Date(2026, 4, 10, 1, 0, 0, 0, loc)
	musicians := []model.AdminMusicianResponse{
		{ID: 1, CreatedAT: time.Date(2026, 1, 31, 12, 0, 0, 0, loc), ISActive: true},
		{ID: 2, CreatedAT: time.Date(2026, 2, 20, 9, 0, 0, 0, loc), ISActive: false},
		{ID: 3, CreatedAT: time.Date(2025, 4, 9, 9, 0, 0, 0, loc)},
	}
	mayNow := time.Date(2026, 5, 2, 0, 0, 0, 0, loc)
	mayMusicians := []model.AdminMusicianResponse{
		{ID: 1, CreatedAT: time.Date(2026, 1, 2, 0, 0, 0, 0, loc)},
		{ID: 2, CreatedAT: time.Date(2026, 1, 2, 0, 0, 0, 0, loc)},
	}

	tests := []struct {
		name  string
		now   time.Time
		ctx   func(t *testing.T) context.Context
		setup func(r *mocks.MockMusicianRepository)
	}{
		{
			name: "charges the latest open period",
			now:  now,
			setup: func(r *mocks.MockMusicianRepository) {
				gomock.InOrder(
					r.EXPECT().GetMusicians(gomock.Any()).Return(musicians, nil),
					r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(map[int]map[string]struct{}{
						3: {"2026-04-09": {}},
					}, nil),
					r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 1, "2026-03-31").Return(nil),
					r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 2, "2026-03-20").Return(nil),
				)
			},
		},
		{
			name: "continues after a musician error",
			now:  mayNow,
			setup: func(r *mocks.MockMusicianRepository) {
				gomock.InOrder(
					r.EXPECT().GetMusicians(gomock.Any()).Return(mayMusicians, nil),
					r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(nil, nil),
					r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 1, "2026-05-02").Return(errors.New("db down")),
					r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 2, "2026-05-02").Return(nil),
				)
			},
		},
		{
			name: "stops the musician after the first failed period",
			now:  mayNow,
			setup: func(r *mocks.MockMusicianRepository) {
				recorded := map[int]map[string]struct{}{1: {"2026-02-02": {}}}
				gomock.InOrder(
					r.EXPECT().GetMusicians(gomock.Any()).Return(mayMusicians[:1], nil),
					r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(recorded, nil),
					r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 1, "2026-03-02").Return(errors.New("db down")),
				)
			},
		},
		{
			name: "get musicians failed",
			now:  now,
			setup: func(r *mocks.MockMusicianRepository) {
				r.EXPECT().GetMusicians(gomock.Any()).Return(nil, errors.New("db down"))
			},
		},
		{
			name: "list periods failed",
			now:  now,
			setup: func(r *mocks.MockMusicianRepository) {
				gomock.InOrder(
					r.EXPECT().GetMusicians(gomock.Any()).Return(musicians[:1], nil),
					r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(nil, errors.New("db down")),
				)
			},
		},
		{
			name: "deadline stops the pass before a charge",
			now:  now,
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				t.Cleanup(cancel)
				return ctx
			},
			setup: func(r *mocks.MockMusicianRepository) {
				gomock.InOrder(
					r.EXPECT().GetMusicians(gomock.Any()).Return(musicians[:1], nil),
					r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(map[int]map[string]struct{}{}, nil),
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newMusicianService(t, test.setup)
			ctx := context.Background()
			if test.ctx != nil {
				ctx = test.ctx(t)
			}
			processMonthlyFees(ctx, svc, test.now)
		})
	}
}

func TestBillingPassStopped(t *testing.T) {
	tests := []struct {
		name string
		ctx  func() context.Context
		want bool
	}{
		{
			name: "open context",
			ctx:  func() context.Context { return context.Background() },
			want: false,
		},
		{
			name: "deadline",
			ctx: func() context.Context {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				t.Cleanup(cancel)
				return ctx
			},
			want: true,
		},
		{
			name: "cancel",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			want: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, billingPassStopped(test.ctx()))
		})
	}
}

func TestProcessMonthlyFeesStopsBeforeNextPeriod(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	ctx, cancel := context.WithCancel(context.Background())
	svc := newMusicianService(t, func(r *mocks.MockMusicianRepository) {
		gomock.InOrder(
			r.EXPECT().GetMusicians(gomock.Any()).Return([]model.AdminMusicianResponse{
				{ID: 1, CreatedAT: time.Date(2026, 1, 2, 0, 0, 0, 0, loc)},
			}, nil),
			r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(map[int]map[string]struct{}{
				1: {"2026-02-02": {}},
			}, nil),
			r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 1, "2026-03-02").DoAndReturn(
				func(context.Context, int, string) error {
					cancel()
					return nil
				},
			),
		)
	})
	processMonthlyFees(ctx, svc, time.Date(2026, 5, 2, 0, 0, 0, 0, loc))
	require.Error(t, ctx.Err())
}

func TestProcessMonthlyFeesCancelUsesParent(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	ctx, cancel := context.WithCancel(context.Background())
	svc := newMusicianService(t, func(r *mocks.MockMusicianRepository) {
		gomock.InOrder(
			r.EXPECT().GetMusicians(gomock.Any()).Return([]model.AdminMusicianResponse{
				{ID: 1, CreatedAT: time.Date(2026, 1, 31, 12, 0, 0, 0, loc)},
			}, nil),
			r.EXPECT().ListMonthlyChargePeriods(gomock.Any()).Return(map[int]map[string]struct{}{}, nil),
			r.EXPECT().ApplyMonthlyCharge(gomock.Any(), 1, "2026-03-31").DoAndReturn(
				func(context.Context, int, string) error {
					cancel()
					return errors.New("db down")
				},
			),
		)
	})
	processMonthlyFees(ctx, svc, time.Date(2026, 4, 10, 1, 0, 0, 0, loc))
	require.Error(t, ctx.Err())
}
