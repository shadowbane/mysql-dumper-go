package models

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Schedule struct {
	model.Model

	ID          string          `json:"id" db:",ulid"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	Hour        int             `json:"hour"`
	Minute      int             `json:"minute" db:",default"`
	DaysOfWeek  db.JSON[[]int]  `json:"days_of_week"`
	IsActive    bool            `json:"is_active" db:",default"`
	LastRunAt   *time.Time      `json:"last_run_at"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`

	DataSources     []DataSource `json:"data_sources,omitempty" db:"-"`
	BackupLogs      []BackupLog  `json:"backup_logs,omitempty" db:"-"`
	HumanDays       string       `json:"human_days" db:"-"`
	HumanTime       string       `json:"human_time" db:"-"`
	NextRunAt       *time.Time   `json:"next_run_at,omitempty" db:"-"`
	DataSourcesCount int         `json:"data_sources_count,omitempty" db:"-"`
}

func (Schedule) TableName() string { return "schedules" }

func (s *Schedule) PopulateComputed(now time.Time) {
	s.HumanDays = s.ComputeHumanDays()
	s.HumanTime = s.ComputeHumanTime()
	s.NextRunAt = s.NextRunTime(now)
	if len(s.DataSources) > 0 {
		s.DataSourcesCount = len(s.DataSources)
	}
}

func (s Schedule) ShouldRunNow(utcNow time.Time) bool {
	if !s.IsActive || len(s.DaysOfWeek.V) == 0 {
		return false
	}
	t := utcNow.UTC()
	day := isoWeekday(t)
	if !slices.Contains(s.DaysOfWeek.V, day) {
		return false
	}
	return t.Hour() == s.Hour && t.Minute() == s.Minute
}

func (s Schedule) ComputeHumanDays() string {
	days := s.DaysOfWeek.V
	if len(days) == 0 {
		return "Never"
	}
	if len(days) == 7 {
		return "Every day"
	}
	if len(days) == 5 && containsAll(days, []int{1, 2, 3, 4, 5}) {
		return "Weekdays"
	}
	if len(days) == 2 && containsAll(days, []int{6, 7}) {
		return "Weekends"
	}
	names := map[int]string{
		1: "Monday", 2: "Tuesday", 3: "Wednesday",
		4: "Thursday", 5: "Friday", 6: "Saturday", 7: "Sunday",
	}
	out := make([]string, 0, len(days))
	for _, d := range days {
		if name, ok := names[d]; ok {
			out = append(out, name)
		}
	}
	return strings.Join(out, ", ")
}

func (s Schedule) ComputeHumanTime() string {
	return fmt.Sprintf("%02d:%02d UTC", s.Hour, s.Minute)
}

func (s Schedule) NextRunTime(utcNow time.Time) *time.Time {
	if !s.IsActive || len(s.DaysOfWeek.V) == 0 {
		return nil
	}
	now := utcNow.UTC()
	if slices.Contains(s.DaysOfWeek.V, isoWeekday(now)) {
		cand := time.Date(now.Year(), now.Month(), now.Day(), s.Hour, s.Minute, 0, 0, time.UTC)
		if now.Before(cand) {
			return &cand
		}
	}
	for i := 1; i <= 7; i++ {
		d := now.AddDate(0, 0, i)
		if slices.Contains(s.DaysOfWeek.V, isoWeekday(d)) {
			cand := time.Date(d.Year(), d.Month(), d.Day(), s.Hour, s.Minute, 0, 0, time.UTC)
			return &cand
		}
	}
	return nil
}

func isoWeekday(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 7
	}
	return int(t.Weekday())
}

func containsAll(haystack, needles []int) bool {
	for _, n := range needles {
		if !slices.Contains(haystack, n) {
			return false
		}
	}
	return true
}
