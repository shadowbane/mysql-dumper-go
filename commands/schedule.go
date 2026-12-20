package commands

import (
	"context"

	"go.laravel.com/schedule"
)

func Schedule(_ context.Context, s *schedule.Schedule) {
	s.Command("backups:dispatch-scheduled").EveryMinute().WithoutOverlapping()
	s.Command("backups:cleanup").DailyAt("02:00").WithoutOverlapping()
	s.Command("backups:reconcile").EveryFifteenMinutes().WithoutOverlapping()
	s.Command("workflow:recover").EveryFiveMinutes().WithoutOverlapping()
	s.Command("workflow:prune").Daily().WithoutOverlapping()
}
