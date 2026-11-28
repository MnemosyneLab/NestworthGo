package desktop

import (
	"context"
	"fmt"
	"strconv"

	"gioui.org/layout"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
)

var taskSummaryLabels = [...]i18n.MessageID{i18n.OverviewTaskAttention, i18n.OverviewTaskReview, i18n.OverviewTaskSessions}

type taskReviewReconciliationCounts struct {
	review, sessions    int
	reviewErr, reconErr error
}

func readReviewAndReconciliationCounts(ctx context.Context, checks taskChecksReader) taskReviewReconciliationCounts {
	page, reviewErr := checks.ListReviewAlertGroupsV2(ctx, domain.ReviewAlertFilter{Status: "unignored"}, "", 50)
	open, reconErr := readReconciliationSessionCount(ctx, checks)
	return taskReviewReconciliationCounts{review: page.Summary.ActionableRules, sessions: open, reviewErr: reviewErr, reconErr: reconErr}
}

func readReconciliationSessionCount(ctx context.Context, checks taskChecksReader) (int, error) {
	sessions, err := checks.ListReconciliationSessions(ctx)
	open := 0
	for _, session := range sessions {
		if session.Status == "in_progress" || session.Status == "paused" {
			open++
		}
	}
	return open, err
}

type taskCategoryCounts [len(taskTabLabels)]int

type taskCategoryBadgeRead struct {
	values   taskCategoryCounts
	complete bool
}

type taskCategoryBadges struct {
	taskCategoryBadgeRead
	request <-chan historyResult[taskCategoryBadgeRead]
	cancel  context.CancelFunc
	loaded  bool
}

func (p *tasksPage) invalidateTaskBadges() {
	badges := &p.taskBadges
	if badges.cancel != nil {
		badges.cancel()
	}
	*badges = taskCategoryBadges{taskCategoryBadgeRead: taskCategoryBadgeRead{values: badges.values}}
}

func (p *tasksPage) readTaskBadges() {
	badges := &p.taskBadges
	if badges.loaded || badges.request != nil || p.checks == nil || p.request != nil ||
		p.reviewRefreshPending() || p.reviewAck.request != nil || p.reviewIgnoreWriting() {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	badges.cancel = cancel
	review := p.review
	badges.request = runHistoryRead(&p.workers, p.invalidate, func() (taskCategoryBadgeRead, error) {
		var result taskCategoryBadgeRead
		var reviewErr error
		// Reuse the visible review's global counts to avoid a concurrent
		// review read invalidating the publication's clock certificate.
		if review != nil {
			result.values[tasksInvestment] = review.Summary.ActionableRules
		} else {
			alerts, err := p.checks.ListReviewAlertGroupsV2(ctx, domain.ReviewAlertFilter{Status: taskReviewStatusUnignored}, "", 50)
			reviewErr = err
			if err == nil {
				result.values[tasksInvestment] = alerts.Summary.ActionableRules
			}
		}
		sessions, reconErr := readReconciliationSessionCount(ctx, p.checks)
		upcoming, upcomingErr := p.service.UpcomingActions(ctx)
		if reconErr == nil {
			result.values[tasksReconciliation] = sessions
		}
		if upcomingErr == nil {
			result.values[tasksUpcoming] = upcoming.Counts.Attention
		}
		result.complete = reviewErr == nil && reconErr == nil && upcomingErr == nil
		return result, nil
	})
}

func (p *tasksPage) updateTaskBadges() {
	badges := &p.taskBadges
	select {
	case result := <-badges.request:
		badges.cancel()
		*badges = taskCategoryBadges{taskCategoryBadgeRead: result.value, loaded: true}
	default:
	}
	p.readTaskBadges()
}

func (p *tasksPage) taskTabButton(gtx layout.Context, view ui.View, tab tasksTab) layout.Dimensions {
	l := view.Language
	button, title := &p.tabs[tab], l.Text(taskTabLabels[tab])
	count, selected := p.taskCategoryCount(tab), p.tab == tab
	if count <= 0 {
		return view.TabSegment(button, title, selected)(gtx)
	}
	visible, tone := strconv.Itoa(count), ui.BadgeWarning
	if count > 99 {
		visible = "99+"
	}
	if tab == tasksReconciliation {
		tone = ui.BadgeNeutral
	}
	description := fmt.Sprintf(l.Text(taskSummaryLabels[tab]), count)
	return view.ButtonOf(button, ui.ButtonSpec{
		Variant: ui.ButtonSegment, Title: title, Name: title, Description: description, Selected: selected, Toggle: true,
		Content: func(gtx layout.Context) layout.Dimensions {
			return (layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}).Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return view.Line(gtx, ui.TextLabel, title, view.Colors.Ink)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return semanticRow(gtx, description, func(gtx layout.Context) layout.Dimensions { return view.Badge(gtx, tone, visible) })
				}))
		},
	})(gtx)
}
