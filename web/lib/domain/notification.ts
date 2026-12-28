import type { NotificationResponse } from "../api/schema";
import type { Lang } from "../i18n";
import { renderNotification } from "../i18n/notifications";
import type { Hue } from "./hue";

/** Render a notification's title/body in the given language (falls back to the server text). */
export function localizedNotification(
  n: Pick<NotificationResponse, "title" | "body" | "data">,
  lang: Lang,
): { title: string; body: string } {
  return renderNotification(lang, n.data ?? undefined, { title: n.title ?? "", body: n.body ?? "" });
}

export function notificationHref(n: Pick<NotificationResponse, "data" | "workspaceId">): string | null {
  const d = n.data ?? {};
  const ws = n.workspaceId ? `ws=${n.workspaceId}` : "";
  const withWs = (path: string) => (ws ? `${path}${path.includes("?") ? "&" : "?"}${ws}` : path);
  const projectId = d.projectId ?? "";
  const target = d.targetID ?? "";
  switch (d.type) {
    case "task_assigned":
    case "task_unassigned":
    case "task_status_updated":
    case "task_fault_holder_assigned":
    case "task_fault_holder_unassigned":
    case "task_deadline_reminder":
    case "task_comment_added":
    case "task_pipeline_failed":
      if (projectId && target) return withWs(`/projects/${projectId}/tasks?task=${target}`);
      return projectId ? withWs(`/projects/${projectId}/tasks`) : withWs("/");
    case "project_member_added":
    case "project_member_role_updated":
    case "project_transferred":
      return target ? withWs(`/projects/${target}/tasks`) : withWs("/");
    case "workspace_member_role_updated":
      return withWs("/settings/members");
    case "workspace_invitation":
      // The invitee isn't in that workspace yet: the switcher lists the invitation to accept.
      return "/";
    case "workspace_member_removed":
    case "project_member_removed":
      return withWs("/");
    case "initiative_created":
      return withWs("/initiatives");
    case "kpi_sheet_to_sign":
    case "kpi_sheet_completed":
    case "kpi_sheet_returned":
      return withWs(`/analytics?tab=sheets&month=${d.period ?? ""}&sheet=${target}`);
    case "late_log_created":
      return withWs("/calendar?tab=late");
    case "project_feedback_created":
      return projectId ? withWs(`/projects/${projectId}/feedback`) : withWs("/");
    case "customer_feedback_created":
      return withWs("/initiatives?tab=feedbacks");
    case "work_schedule_registration":
      return d.memberId ? withWs(`/calendar?tab=pending&member=${d.memberId}`) : withWs("/calendar?tab=pending");
    case "attendance_check_in_reminder":
    case "attendance_check_out_reminder":
    case "work_schedule_approved":
    case "work_schedule_rejected":
    case "attendance_correction_request_approved":
    case "attendance_correction_request_rejected":
      return withWs("/calendar");
    case "attendance_correction_request_submitted":
      return withWs("/calendar?tab=requests");
    default:
      return null;
  }
}

export type NotificationKind = "task" | "comment" | "approval" | "attendance" | "member" | "feedback" | "other";

export function notificationKind(type?: string): NotificationKind {
  if (!type) return "other";
  if (type === "task_comment_added") return "comment";
  if (type.startsWith("task_")) return "task";
  if (type.startsWith("kpi_sheet")) return "approval";
  if (type.startsWith("attendance") || type.startsWith("work_schedule") || type === "late_log_created") return "attendance";
  if (type.includes("member") || type === "workspace_invitation") return "member";
  if (type.includes("feedback") || type === "initiative_created") return "feedback";
  return "other";
}

export const KIND_HUE: Record<string, Hue> = {
  task: "blue",
  comment: "cyan",
  approval: "violet",
  attendance: "teal",
  member: "green",
  feedback: "pink",
  other: "blue",
  overdue: "rose",
  due: "orange",
};
