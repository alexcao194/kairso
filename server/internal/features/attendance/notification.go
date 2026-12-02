package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/alexcao194/kairso/internal/features/notification"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/vntime"
)

type notificationPublisher struct {
	svc notification.Service
}

func NewNotificationPublisher(svc notification.Service) ScheduleNotificationPublisher {
	return notificationPublisher{svc: svc}
}

// emit renders the title/body in the default locale from the catalog and
// publishes the notification. params feed the message template; extra carries
// non-template data (ids, raw values) merged into the stored data map.
func (p notificationPublisher) emit(ctx context.Context, recipientID, workspaceID, ntype string, params, extra map[string]string) error {
	data := map[string]string{"type": ntype, "workspaceId": workspaceID}
	for k, v := range params {
		data[k] = v
	}
	for k, v := range extra {
		data[k] = v
	}
	title, body := i18n.RenderNotification(i18n.Default, ntype, params)
	return p.svc.Publish(ctx, notification.NotificationEvent{
		UserID:      recipientID,
		WorkspaceID: workspaceID,
		Title:       title,
		Body:        body,
		Data:        data,
	})
}

func (p notificationPublisher) PublishWorkScheduleRegistration(ctx context.Context, event ScheduleNotificationEvent) error {
	registrant := event.MemberName
	if registrant == "" {
		registrant = "Một thành viên workspace"
	}
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, event.Type,
		map[string]string{"registrant": registrant, "fromDate": event.FromDate, "toDate": event.ToDate},
		map[string]string{"memberId": event.MemberID})
}

func (p notificationPublisher) PublishWorkScheduleDecision(ctx context.Context, event ScheduleNotificationEvent) error {
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, event.Type,
		map[string]string{"fromDate": event.FromDate, "toDate": event.ToDate},
		map[string]string{"memberId": event.MemberID})
}

// describeCheckRequestSession builds a short, localized phrase for the session a
// correction request refers to, from its check-in/out times.
// clock formats an RFC 3339 instant as Vietnam wall time ("08:00 30/11/2026"); the raw UTC string
// ("2026-11-30T01:00:00Z") was shown to people before.
func clock(v string) (hm, day string) {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return v, ""
	}
	t = t.In(vntime.Location)
	return t.Format("15:04"), t.Format("02/01/2006")
}

func describeCheckRequestSession(locale string, event CheckRequestNotificationEvent) string {
	en := i18n.Normalize(locale) == "en"
	inHM, inDay := clock(event.CheckInAt)
	outHM, outDay := clock(event.CheckOutAt)
	switch {
	case event.CheckInAt != "" && event.CheckOutAt != "":
		if inDay == outDay {
			if en {
				return fmt.Sprintf("%s–%s on %s", inHM, outHM, inDay)
			}
			return fmt.Sprintf("%s–%s ngày %s", inHM, outHM, inDay)
		}
		if en {
			return fmt.Sprintf("from %s %s to %s %s", inHM, inDay, outHM, outDay)
		}
		return fmt.Sprintf("từ %s %s đến %s %s", inHM, inDay, outHM, outDay)
	case event.CheckInAt != "":
		if en {
			return fmt.Sprintf("check-in at %s %s", inHM, inDay)
		}
		return fmt.Sprintf("check-in lúc %s ngày %s", inHM, inDay)
	default:
		if en {
			return fmt.Sprintf("check-out at %s %s", outHM, outDay)
		}
		return fmt.Sprintf("check-out lúc %s ngày %s", outHM, outDay)
	}
}

func (p notificationPublisher) PublishDailyReportReminder(ctx context.Context, event DailyReportReminderEvent) error {
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, NotificationTypeDailyReportReminder,
		nil, map[string]string{"reportDate": event.Date})
}

func (p notificationPublisher) PublishCheckRequestSubmitted(ctx context.Context, event CheckRequestNotificationEvent) error {
	requester := event.MemberName
	if requester == "" {
		requester = "Một thành viên workspace"
	}
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, event.Type,
		map[string]string{"requester": requester, "session": describeCheckRequestSession(i18n.Default, event)},
		map[string]string{"memberId": event.MemberID, "targetID": event.RequestID, "checkInAt": event.CheckInAt, "checkOutAt": event.CheckOutAt})
}

func (p notificationPublisher) PublishCheckRequestDecision(ctx context.Context, event CheckRequestNotificationEvent) error {
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, event.Type,
		map[string]string{"session": describeCheckRequestSession(i18n.Default, event)},
		map[string]string{"memberId": event.MemberID, "targetID": event.RequestID, "checkInAt": event.CheckInAt, "checkOutAt": event.CheckOutAt})
}

func (p notificationPublisher) PublishAttendanceReminder(ctx context.Context, event AttendanceReminderEvent) error {
	return p.emit(ctx, event.RecipientID, event.WorkspaceID, event.Type,
		map[string]string{"sessionTime": event.SessionTime},
		map[string]string{"sessionId": event.SessionID, "scheduleDate": event.ScheduleDate, "sessionAt": event.SessionTime})
}
