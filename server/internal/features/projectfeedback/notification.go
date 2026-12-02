package projectfeedback

import (
	"context"
	"log/slog"

	"github.com/alexcao194/kairso/internal/features/notification"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

const NotificationTypeProjectFeedbackCreated = "project_feedback_created"

// Notifier tells the project's managers about a new feedback (in-app inbox + push).
type Notifier interface {
	Publish(ctx context.Context, event notification.NotificationEvent) error
}

// SetNotifier enables inbox notifications for new feedback.
func (s *service) SetNotifier(n Notifier) { s.notifier = n }

// notifyCreated is best effort: a failed notification never fails the feedback itself.
func (s *service) notifyCreated(ctx context.Context, f *ProjectFeedbackResponse, callerID string) {
	if s.notifier == nil || f == nil {
		return
	}
	pid, err := pgutil.ParseUUID(f.ProjectID)
	if err != nil {
		return
	}
	rows, err := s.repo.ListFeedbackRecipients(ctx, pid)
	if err != nil {
		slog.Warn("feedback notification recipients", "err", err)
		return
	}
	for _, r := range rows {
		userID := pgutil.UUIDToString(r.UserID)
		if userID == callerID {
			continue
		}
		params := map[string]string{"projectName": r.ProjectName, "featureName": f.FeatureName, "submitter": f.SubmitterName}
		title, body := i18n.RenderNotification(i18n.Default, NotificationTypeProjectFeedbackCreated, params)
		data := map[string]string{
			"type": NotificationTypeProjectFeedbackCreated, "targetID": f.ID, "projectId": f.ProjectID,
			"workspaceId": pgutil.UUIDToString(r.WorkspaceID),
		}
		for k, v := range params {
			data[k] = v
		}
		if err := s.notifier.Publish(ctx, notification.NotificationEvent{
			UserID: userID, WorkspaceID: pgutil.UUIDToString(r.WorkspaceID), Title: title, Body: body, Data: data,
		}); err != nil {
			slog.Warn("feedback notification", "err", err)
		}
	}
}
