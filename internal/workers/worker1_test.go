package workers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
)

type billingFake struct {
	musicians []model.AdminMusicianResponse
	periods   map[int]map[string]struct{}
	applied   []string
	applyErr  map[int]error
}

func (f *billingFake) GetMusicians(context.Context) ([]model.AdminMusicianResponse, error) {
	return f.musicians, nil
}

func (f *billingFake) ListMonthlyChargePeriods(context.Context) (map[int]map[string]struct{}, error) {
	return f.periods, nil
}

func (f *billingFake) ApplyMonthlyCharge(_ context.Context, musicianID int, period string) error {
	if err := f.applyErr[musicianID]; err != nil {
		return err
	}
	f.applied = append(f.applied, period)
	return nil
}

func TestProcessMonthlyFeesChargesLatestOpenPeriod(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	now := time.Date(2026, 4, 10, 1, 0, 0, 0, loc)
	fake := &billingFake{
		musicians: []model.AdminMusicianResponse{
			{
				ID:        1,
				CreatedAT: time.Date(2026, 1, 31, 12, 0, 0, 0, loc),
				ISActive:  true,
			},
			{
				ID:        2,
				CreatedAT: time.Date(2026, 2, 20, 9, 0, 0, 0, loc),
				ISActive:  false,
			},
			{
				ID:        3,
				CreatedAT: time.Date(2025, 4, 9, 9, 0, 0, 0, loc),
			},
		},
		periods: map[int]map[string]struct{}{
			3: {"2026-04-09": {}},
		},
	}

	processMonthlyFees(context.Background(), fake, now)

	if len(fake.applied) != 2 {
		t.Fatalf("applied %v, want two charges", fake.applied)
	}
	if fake.applied[0] != "2026-03-31" || fake.applied[1] != "2026-03-20" {
		t.Fatalf("applied %v, want 2026-03-31 and 2026-03-20", fake.applied)
	}
}

func TestProcessMonthlyFeesContinuesAfterMusicianError(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	now := time.Date(2026, 5, 2, 0, 0, 0, 0, loc)
	fake := &billingFake{
		musicians: []model.AdminMusicianResponse{
			{ID: 1, CreatedAT: time.Date(2026, 1, 2, 0, 0, 0, 0, loc)},
			{ID: 2, CreatedAT: time.Date(2026, 1, 2, 0, 0, 0, 0, loc)},
		},
		applyErr: map[int]error{1: errors.New("db down")},
	}

	processMonthlyFees(context.Background(), fake, now)

	if len(fake.applied) != 1 {
		t.Fatalf("applied %v, want the second musician to be charged", fake.applied)
	}
}
