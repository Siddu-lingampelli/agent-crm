// Package dashboard implements dashboard metrics aggregation.
package dashboard

import (
	"context"
	"log/slog"
	"time"

	"crm.local/internal/permissions"
	"crm.local/internal/repository"
)

// Service aggregates dashboard metrics from various services.
type Service struct {
	dealRepo       *repository.DealRepository
	leadRepo       *repository.LeadRepository
	taskRepo       *repository.TaskRepository
	companyRepo    *repository.CompanyRepository
	contactRepo    *repository.ContactRepository
	activityLoader func(ctx context.Context, workspaceID string, limit int) ([]ActivityItem, error)
	log            *slog.Logger
}

// SetActivityLoader attaches a loader for recent workspace activity (e.g. audit_logs).
func (s *Service) SetActivityLoader(fn func(ctx context.Context, workspaceID string, limit int) ([]ActivityItem, error)) {
	s.activityLoader = fn
}

// New returns a dashboard service.
func New(
	dealRepo *repository.DealRepository,
	leadRepo *repository.LeadRepository,
	taskRepo *repository.TaskRepository,
	companyRepo *repository.CompanyRepository,
	contactRepo *repository.ContactRepository,
	log *slog.Logger,
) *Service {
	return &Service{
		dealRepo:    dealRepo,
		leadRepo:    leadRepo,
		taskRepo:    taskRepo,
		companyRepo: companyRepo,
		contactRepo: contactRepo,
		log:         log,
	}
}

// DashboardMetrics contains all dashboard metrics.
type DashboardMetrics struct {
	// Primary currency inferred from workspace deals (empty when no deals exist).
	Currency string `json:"currency,omitempty"`

	// Pipeline metrics
	OpenPipelineValue     int64                 `json:"open_pipeline_value"`
	WeightedPipelineValue int64                 `json:"weighted_pipeline_value"`
	PipelineStages        []PipelineStageMetric `json:"pipeline_stages"`

	// Lead metrics
	NewLeadsCount    int `json:"new_leads_count"`
	NewLeadsThisWeek int `json:"new_leads_this_week"`

	// Task metrics
	TasksDueCount     int `json:"tasks_due_count"`
	TasksOverdueCount int `json:"tasks_overdue_count"`

	// Key metrics
	WinRate            float64 `json:"win_rate"`
	AvgDealSize        int64   `json:"avg_deal_size"`
	SalesCycleDays     int     `json:"sales_cycle_days"`
	LeadConversionRate float64 `json:"lead_conversion_rate"`

	// Recent activity
	Insights       repository.DashboardInsights `json:"insights"`
	RecentActivity []ActivityItem               `json:"recent_activity"`
}

// PipelineStageMetric represents a pipeline stage with metrics.
type PipelineStageMetric struct {
	StageID   string `json:"stage_id"`
	StageName string `json:"stage_name"`
	Category  string `json:"category"`
	Currency  string `json:"currency"`
	Count     int    `json:"count"`
	Value     int64  `json:"value"`
	Color     string `json:"color"`
	Position  int    `json:"position"`
}

// ActivityItem represents a recent activity.
type ActivityItem struct {
	ID          string `json:"id"`
	UserName    string `json:"user_name"`
	UserAvatar  string `json:"user_avatar"`
	Action      string `json:"action"`
	Target      string `json:"target"`
	TargetURL   string `json:"target_url"`
	Time        string `json:"time"`
	Description string `json:"description"`
}

// GetDashboardMetrics returns aggregated dashboard metrics.
func (s *Service) GetDashboardMetrics(ctx context.Context, actor permissions.AuthContext, scopeDay ...time.Time) (*DashboardMetrics, error) {
	if err := permissions.Authorize(actor, "dashboard:read"); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	workspaceID := actor.WorkspaceID
	day := now
	if len(scopeDay) > 0 {
		day = scopeDay[0]
	}

	totals, err := s.dealRepo.DashboardTotals(ctx, workspaceID, day)
	if err != nil {
		return nil, err
	}
	openPipelineValue := totals.OpenValue
	weightedPipelineValue := totals.WeightedValue
	newLeadsCount := totals.NewLeads
	newLeadsThisWeek := totals.NewLeadsThisWeek
	tasksDueCount := totals.TasksDue
	tasksOverdueCount := totals.TasksOverdue
	winRate := totals.WinRate
	avgDealSize := totals.AvgDealSize
	salesCycleDays := totals.SalesCycleDays
	leadConversionRate := totals.LeadConversionRate
	insights, err := s.dealRepo.DashboardInsights(ctx, workspaceID, day, now)
	if err != nil {
		return nil, err
	}
	pipelineStages := make([]PipelineStageMetric, 0, len(insights.Stages))
	for _, stage := range insights.Stages {
		color := "#4A38F5"
		switch stage.Category {
		case "won":
			color = "#16A34A"
		case "lost":
			color = "#DC2626"
		}
		pipelineStages = append(pipelineStages, PipelineStageMetric{
			StageID:   stage.ID,
			StageName: stage.Name,
			Category:  stage.Category,
			Currency:  stage.Currency,
			Count:     stage.Count,
			Value:     stage.Value,
			Color:     color,
			Position:  stage.Position,
		})
	}
	// Populate recent activity from the attached audit-log loader when configured.
	recentActivity := []ActivityItem{}
	if s.activityLoader != nil {
		if items, aerr := s.activityLoader(ctx, workspaceID, 10); aerr == nil && items != nil {
			recentActivity = items
		}
	}
	currency := ""
	if len(insights.Currencies) == 1 {
		currency = insights.Currencies[0].Currency
	}

	return &DashboardMetrics{
		Currency:              currency,
		OpenPipelineValue:     openPipelineValue,
		WeightedPipelineValue: weightedPipelineValue,
		PipelineStages:        pipelineStages,
		NewLeadsCount:         newLeadsCount,
		NewLeadsThisWeek:      newLeadsThisWeek,
		TasksDueCount:         tasksDueCount,
		TasksOverdueCount:     tasksOverdueCount,
		WinRate:               winRate,
		AvgDealSize:           avgDealSize,
		SalesCycleDays:        salesCycleDays,
		LeadConversionRate:    leadConversionRate,
		Insights:              insights,
		RecentActivity:        recentActivity,
	}, nil
}
