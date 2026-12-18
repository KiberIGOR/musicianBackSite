package repository

import "testing"

func TestImageStatusesClaimable(t *testing.T) {
	tests := []struct {
		name     string
		statuses []string
		ok       bool
	}{
		{name: "empty", statuses: nil, ok: false},
		{name: "pending", statuses: []string{imageStatusPending}, ok: true},
		{name: "used", statuses: []string{imageStatusUsed}, ok: true},
		{name: "pending and used", statuses: []string{imageStatusPending, imageStatusUsed}, ok: true},
		{name: "deleting", statuses: []string{imageStatusDeleting}, ok: false},
		{name: "deleted", statuses: []string{imageStatusDeleted}, ok: false},
		{name: "pending and deleted", statuses: []string{imageStatusPending, imageStatusDeleted}, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := imageStatusesClaimable(tt.statuses); got != tt.ok {
				t.Fatalf("imageStatusesClaimable(%v) = %v, want %v", tt.statuses, got, tt.ok)
			}
		})
	}
}

func TestImageReleaseTarget(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		referenced bool
		next       string
		ok         bool
	}{
		{name: "release used", status: imageStatusUsed, next: imageStatusPending, ok: true},
		{name: "keep pending while referenced", status: imageStatusPending, referenced: true, next: imageStatusUsed, ok: true},
		{name: "used stays used while referenced", status: imageStatusUsed, referenced: true},
		{name: "pending stays pending", status: imageStatusPending},
		{name: "deleting stays", status: imageStatusDeleting},
		{name: "deleting stays while referenced", status: imageStatusDeleting, referenced: true},
		{name: "deleted stays", status: imageStatusDeleted},
		{name: "deleted stays while referenced", status: imageStatusDeleted, referenced: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, ok := imageReleaseTarget(tt.status, tt.referenced)
			if ok != tt.ok || next != tt.next {
				t.Fatalf("imageReleaseTarget(%s, %v) = (%s, %v), want (%s, %v)", tt.status, tt.referenced, next, ok, tt.next, tt.ok)
			}
		})
	}
}
