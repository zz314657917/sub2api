package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type annualReportProfileStub struct {
	UserRepository
	id   int64
	user *User
	err  error
}

func (s *annualReportProfileStub) GetByID(_ context.Context, id int64) (*User, error) {
	s.id = id
	return s.user, s.err
}

type annualReportRollupStub struct {
	UsageLogRepository
	id         int64
	start, end time.Time
	rows       []UserAnnualUsageDailyStat
}

func (s *annualReportRollupStub) GetUserAnnualUsageDailyStats(_ context.Context, id int64, start, end time.Time) ([]UserAnnualUsageDailyStat, time.Time, error) {
	s.id, s.start, s.end = id, start, end
	if len(s.rows) == 0 {
		return nil, time.Time{}, nil
	}
	return s.rows, s.rows[0].Date, nil
}

type annualReportDetailStub struct {
	annualReportRollupStub
	detailID                int64
	yearStart, yearEnd, now time.Time
	topModels               []UserAnnualReportModelStat
	last                    time.Time
	err                     error
}

func (s *annualReportDetailStub) GetUserAnnualUsageHighlights(_ context.Context, id int64, start, end, now time.Time) ([]UserAnnualReportModelStat, time.Time, error) {
	s.detailID, s.yearStart, s.yearEnd, s.now = id, start, end, now
	return s.topModels, s.last, s.err
}

func TestAnnualReportSummaryAndSiteDay(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Date(2026, 2, 1, 0, 3, 12, 0, loc)
	dailyDate := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC) // A SQL date, not an instant in site time.
	repo := &annualReportDetailStub{
		annualReportRollupStub: annualReportRollupStub{rows: []UserAnnualUsageDailyStat{{
			Date: dailyDate, Requests: 5, Tokens: 120, InputTokens: 70, OutputTokens: 50, ActualCost: 0.5, NightRequests: 3,
		}}},
		topModels: []UserAnnualReportModelStat{{Model: "model-alias", Requests: 2, Tokens: 100}, {Model: "another-alias", Requests: 3, Tokens: 20}},
		last:      now.UTC(),
	}
	users := &annualReportProfileStub{user: &User{ID: 42, Username: "星群玩家", Email: "private@example.test", CreatedAt: now.Add(-5 * time.Minute).UTC()}}
	report, err := NewUsageService(repo, users, nil, nil).GetUserAnnualReport(context.Background(), 42, 2026, loc.String(), now.UTC())
	require.NoError(t, err)
	require.Equal(t, int64(42), users.id)
	require.Equal(t, int64(42), repo.id)
	require.Equal(t, int64(42), repo.detailID)
	require.Equal(t, "2026-01-01T00:00:00+08:00", repo.start.Format(time.RFC3339))
	require.Equal(t, "2026-02-02T00:00:00+08:00", repo.end.Format(time.RFC3339))
	require.True(t, repo.yearStart.Equal(repo.start))
	require.Equal(t, "2027-01-01T00:00:00+08:00", repo.yearEnd.Format(time.RFC3339))
	require.True(t, repo.now.Equal(now))
	require.Equal(t, "星***", *report.MaskedUsername)
	require.Equal(t, 2, *report.DaysSinceRegistration)
	require.Equal(t, repo.topModels, report.TopModels)
	require.Equal(t, report.TopModels[0].Model, *report.FavoriteModel)
	require.Equal(t, "2026-02-01T00:03:12+08:00", *report.LastCallAt)
	require.Equal(t, UserAnnualReportCoverage{StartDate: "2026-02-01", EndDateExclusive: "2026-02-02", Status: "partial"}, report.Coverage)
	require.Equal(t, UserAnnualReportSummary{Requests: 5, Tokens: 120, InputTokens: 70, OutputTokens: 50, ActualCost: 0.5, ActiveDays: 1, NightRequests: 3}, report.Summary)
	require.Len(t, report.Monthly, 12)
	require.Equal(t, UserAnnualReportMonth{Month: "2026-02", Available: true, Requests: 5, Tokens: 120, ActualCost: 0.5}, report.Monthly[1])
	require.False(t, report.Monthly[0].Available)
	require.False(t, report.Monthly[2].Available)
	require.Equal(t, []UserAnnualReportPeakDay{{Date: "2026-02-01", Requests: 5, Tokens: 120, ActualCost: 0.5}}, report.PeakDays)
}

func TestAnnualReportDailyUsagePreservesRecordedDatesAndZeroRows(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	now := time.Date(2026, 2, 5, 0, 3, 0, 0, loc)
	// SQL DATE values carry a civil date, even when decoded at UTC midnight.
	day := func(month time.Month, day int) time.Time {
		return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC)
	}
	repo := &annualReportRollupStub{rows: []UserAnnualUsageDailyStat{
		{Date: day(time.January, 31), Requests: 2, Tokens: 21, ActualCost: 0.23},
		{Date: day(time.February, 1), Tokens: 1},
		{Date: day(time.February, 2), ActualCost: 0.17},
		{Date: day(time.February, 4), Requests: 3, Tokens: 150},
		{Date: day(time.February, 5), Requests: 1},
	}}

	report, err := NewUsageService(repo, nil, nil, nil).GetUserAnnualReport(context.Background(), 42, 2026, loc.String(), now.UTC())
	require.NoError(t, err)
	require.Equal(t, int64(42), repo.id)
	require.Equal(t, "2026-02-06T00:00:00-05:00", repo.end.Format(time.RFC3339))
	require.Equal(t, []UserAnnualReportDailyUsage{
		{Date: "2026-01-31", Requests: 2, Tokens: 21},
		{Date: "2026-02-01", Tokens: 1},
		{Date: "2026-02-02"},
		{Date: "2026-02-04", Requests: 3, Tokens: 150},
		{Date: "2026-02-05", Requests: 1},
	}, report.DailyUsage)
	require.Equal(t, 4, report.Summary.ActiveDays)
	require.Equal(t, []UserAnnualReportPeakDay{
		{Date: "2026-02-04", Requests: 3, Tokens: 150},
		{Date: "2026-01-31", Requests: 2, Tokens: 21, ActualCost: 0.23},
		{Date: "2026-02-01", Tokens: 1},
	}, report.PeakDays)
}

func TestAnnualReportYearBounds(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(1, 0, 0)
	for _, tc := range []struct {
		name               string
		now, created, last time.Time
		queried, hasLast   bool
		days               int
	}{
		{"before site year", start.Add(-time.Nanosecond), start, start, false, false, 0},
		{"exact site year start", start, start, start, true, true, 1},
		{"detail from future same day", start, start, start.Add(time.Second), true, false, 1},
		{"prior-year detail", end, start, start.Add(-time.Second), true, false, 365},
		{"year end is exclusive", end, start, end, true, false, 365},
		{"later generation freezes at year end", end.AddDate(0, 2, 0), start.AddDate(-1, 0, 0), end.Add(-time.Second), true, true, 730},
		{"registered after report year", end.AddDate(0, 0, 1), end, time.Time{}, true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &annualReportDetailStub{last: tc.last}
			users := &annualReportProfileStub{user: &User{ID: 7, CreatedAt: tc.created}}
			report, err := NewUsageService(repo, users, nil, nil).GetUserAnnualReport(context.Background(), 7, 2026, loc.String(), tc.now.UTC())
			require.NoError(t, err)
			require.Equal(t, tc.queried, repo.id == 7)
			require.Equal(t, tc.queried, repo.detailID == 7)
			require.Equal(t, tc.hasLast, report.LastCallAt != nil)
			require.Equal(t, []UserAnnualReportDailyUsage{}, report.DailyUsage)
			require.Nil(t, report.FavoriteModel)
			require.Equal(t, []UserAnnualReportModelStat{}, report.TopModels)
			if tc.days == 0 {
				require.Nil(t, report.DaysSinceRegistration)
			} else {
				require.Equal(t, tc.days, *report.DaysSinceRegistration)
			}
			if !tc.now.Before(end) {
				require.True(t, end.Equal(repo.end))
			}
		})
	}
}

func TestAnnualReportMissingHighlightsDoesNotChangeRollups(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	daily := annualReportRollupStub{rows: []UserAnnualUsageDailyStat{{Date: now, Requests: 9}}}
	broken := errors.New("details unavailable")
	for name, repo := range map[string]UsageLogRepository{
		"no details adapter": &daily,
		"no retained rows":   &annualReportDetailStub{annualReportRollupStub: daily},
		"detail query error": &annualReportDetailStub{annualReportRollupStub: daily, topModels: []UserAnnualReportModelStat{{Model: "ignore this", Requests: 1}}, last: now, err: broken},
	} {
		t.Run(name, func(t *testing.T) {
			users := &annualReportProfileStub{user: &User{Username: "private@example.test", CreatedAt: now}, err: broken}
			report, err := NewUsageService(repo, users, nil, nil).GetUserAnnualReport(context.Background(), 99, 2026, "UTC", now)
			require.NoError(t, err)
			require.Nil(t, report.MaskedUsername)
			require.Nil(t, report.DaysSinceRegistration)
			require.Nil(t, report.FavoriteModel)
			require.Nil(t, report.LastCallAt)
			require.Equal(t, []UserAnnualReportModelStat{}, report.TopModels)
			require.Equal(t, int64(9), report.Summary.Requests)
			require.Equal(t, "partial", report.Coverage.Status)
			require.True(t, report.Monthly[8].Available)
			require.False(t, report.Monthly[7].Available)
		})
	}
}

type annualReportDeadlineStub struct {
	annualReportRollupStub
	deadline time.Time
}

func (s *annualReportDeadlineStub) GetUserAnnualUsageHighlights(ctx context.Context, _ int64, _, _, _ time.Time) ([]UserAnnualReportModelStat, time.Time, error) {
	s.deadline, _ = ctx.Deadline()
	return nil, time.Time{}, context.DeadlineExceeded
}

func TestAnnualReportDetailDeadlineDoesNotFailReport(t *testing.T) {
	now := time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)
	repo := &annualReportDeadlineStub{annualReportRollupStub: annualReportRollupStub{rows: []UserAnnualUsageDailyStat{{Date: now, Requests: 7}}}}
	started := time.Now()
	report, err := NewUsageService(repo, nil, nil, nil).GetUserAnnualReport(context.Background(), 42, 2026, "UTC", now)
	require.NoError(t, err)
	require.False(t, repo.deadline.Before(started.Add(annualReportHighlightsTimeout)))
	require.False(t, repo.deadline.After(time.Now().Add(annualReportHighlightsTimeout)))
	require.EqualValues(t, 7, report.Summary.Requests)
	require.Nil(t, report.FavoriteModel)
	require.Nil(t, report.LastCallAt)
	require.Equal(t, []UserAnnualReportModelStat{}, report.TopModels)
}

func TestAnnualReportMaskedUsername(t *testing.T) {
	for username, want := range map[string]string{"  星群  ": "星***", "Alex": "A***", "🐉星群": "🐉***", "e\u0301toile": "é***"} {
		t.Run(username, func(t *testing.T) { require.Equal(t, want, *annualReportMaskedUsername(username)) })
	}
	for _, username := range []string{"", "星", " \t ", "private@example.test", "小明＠邮箱", "https://contact.test/name", "+86 138-1234-5678", "（０３）１２３４５６７８", "12345678", "Alice\u202eXYZ"} {
		t.Run(username, func(t *testing.T) { require.Nil(t, annualReportMaskedUsername(username)) })
	}
}

func TestAnnualReportRegistrationDaysAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	created := time.Date(2026, 3, 7, 23, 55, 0, 0, loc)
	cutoff := time.Date(2026, 3, 9, 0, 5, 0, 0, loc)
	require.Less(t, cutoff.Sub(created), 24*time.Hour)
	require.Equal(t, 3, *annualReportRegistrationDays(created, cutoff, loc))
	require.Equal(t, 1, *annualReportRegistrationDays(created, created, loc))
	require.Nil(t, annualReportRegistrationDays(time.Time{}, cutoff, loc))
	require.Nil(t, annualReportRegistrationDays(cutoff.Add(time.Second), cutoff, loc))
}
