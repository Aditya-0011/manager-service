package portfolio

import (
	"testing"
	"time"

	"github.com/Aditya-0011/common/contracts/go/manager"
)

func TestCalculateTotalTenure(t *testing.T) {
	now := time.Now()
	elevenMonthsAgo := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -11, 0)

	tests := []struct {
		name      string
		positions []*manager.Position
		want      string
	}{
		{
			name:      "no positions",
			positions: nil,
			want:      "",
		},
		{
			name: "single month",
			positions: []*manager.Position{
				{Start: "2020-01", End: "2020-01"},
			},
			want: "1 mo",
		},
		{
			name: "two years month precision",
			positions: []*manager.Position{
				{Start: "2018-01", End: "2019-12"},
			},
			want: "2 yrs",
		},
		{
			name: "day precision counts calendar months",
			positions: []*manager.Position{
				{Start: "2020-01-31", End: "2020-02-01"},
			},
			want: "2 mos",
		},
		{
			name: "overlapping positions merge",
			positions: []*manager.Position{
				{Start: "2020-01", End: "2020-06"},
				{Start: "2020-04", End: "2020-12"},
			},
			want: "1 yr",
		},
		{
			name: "adjacent positions merge",
			positions: []*manager.Position{
				{Start: "2020-07", End: "2020-12"},
				{Start: "2020-01", End: "2020-06"},
			},
			want: "1 yr",
		},
		{
			name: "gap is not counted",
			positions: []*manager.Position{
				{Start: "2020-01", End: "2020-03"},
				{Start: "2021-01", End: "2021-02"},
			},
			want: "5 mos",
		},
		{
			name: "years and months",
			positions: []*manager.Position{
				{Start: "2019-01", End: "2020-02"},
			},
			want: "1 yr 2 mos",
		},
		{
			name: "contained position",
			positions: []*manager.Position{
				{Start: "2019-01", End: "2021-12"},
				{Start: "2020-03", End: "2020-05"},
			},
			want: "3 yrs",
		},
		{
			name: "present runs to the current month",
			positions: []*manager.Position{
				{Start: elevenMonthsAgo.Format("2006-01"), End: "Present"},
			},
			want: "1 yr",
		},
		{
			name: "empty end means present",
			positions: []*manager.Position{
				{Start: elevenMonthsAgo.Format("2006-01-02"), End: ""},
			},
			want: "1 yr",
		},
		{
			name: "invalid dates are skipped",
			positions: []*manager.Position{
				{Start: "bad", End: "2020-01"},
				{Start: "2020-01", End: "2020-02"},
			},
			want: "2 mos",
		},
		{
			name: "only invalid dates",
			positions: []*manager.Position{
				{Start: "bad", End: "worse"},
			},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := calculateTotalTenure(tt.positions); got != tt.want {
				t.Errorf("calculateTotalTenure() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnitCount(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{1, "1 yr"},
		{2, "2 yrs"},
		{0, "0 yrs"},
	}

	for _, tt := range tests {
		if got := unitCount(tt.n, "yr", "yrs"); got != tt.want {
			t.Errorf("unitCount(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestValidatePosition(t *testing.T) {
	str := func(s string) *string { return &s }

	tests := []struct {
		name    string
		start   string
		end     *string
		wantErr string
	}{
		{name: "month precision", start: "2020-01", end: str("2020-02")},
		{name: "day precision", start: "2020-01-15", end: str("2020-02-01")},
		{name: "mixed precision", start: "2020-01", end: str("2020-01-31")},
		{name: "same month", start: "2020-01", end: str("2020-01")},
		{name: "nil end", start: "2020-01", end: nil},
		{name: "empty end", start: "2020-01", end: str("")},
		{name: "present end", start: "2020-01", end: str("Present")},
		{name: "invalid start", start: "2020/01", end: nil, wantErr: "Invalid start date format in position 1"},
		{name: "invalid month", start: "2020-13", end: nil, wantErr: "Invalid start date format in position 1"},
		{name: "invalid end", start: "2020-01", end: str("soon"), wantErr: "Invalid end date format in position 1"},
		{name: "start after end", start: "2020-03", end: str("2020-02"), wantErr: "Start date cannot be greater than end date in position 1"},
		{name: "day start after month end", start: "2020-01-15", end: str("2020-01"), wantErr: "Start date cannot be greater than end date in position 1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePosition(tt.start, tt.end, 0)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("validatePosition() error = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("validatePosition() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
