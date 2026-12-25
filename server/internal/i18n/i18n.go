// Package i18n holds the server-side message catalog used to render
// notifications (and push payloads) in a user's locale. Clients (web, mobile)
// keep their own mirrors of these keys; this package is the source of truth for
// anything the server must render itself — notably push notifications, where
// the recipient's device shows text the server produced.
package i18n

import (
	"slices"
	"strings"
)

// Default is the locale used when a user has none set or an unknown one.
const Default = "vi"

// Languages lists the supported locales. The Vietnamese text in the code is the message ID;
// every other language has a file in locales/.
var Languages = []string{"vi", "en", "zh", "es", "fr", "de", "pt", "ru", "ja", "ko", "id", "hi"}

// IsSupported reports whether locale has a catalog.
func IsSupported(locale string) bool { return slices.Contains(Languages, locale) }

// Normalize returns the supported language of a locale ("pt-BR" → "pt"), otherwise Default.
func Normalize(locale string) string {
	if l, ok := match(locale); ok {
		return l
	}
	return Default
}

func match(locale string) (string, bool) {
	l, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(locale)), "-")
	l, _, _ = strings.Cut(l, "_")
	if l == "in" { // Java's old code for Indonesian
		l = "id"
	}
	return l, IsSupported(l)
}

var workspaceRole = map[string]map[string]string{
	"vi": {"holder": "chủ workspace", "admin": "quản trị viên", "member": "thành viên"},
	"en": {"holder": "owner", "admin": "admin", "member": "member"},
}

var projectRole = map[string]map[string]string{
	"vi": {"holder": "chủ dự án", "admin": "quản trị viên", "member": "thành viên"},
	"en": {"holder": "owner", "admin": "admin", "member": "member"},
}

var taskStatus = map[string]map[string]string{
	"vi": {
		"backlog": "Backlog", "todo": "Cần làm", "in_progress": "Đang làm",
		"review": "Chờ duyệt", "done": "Hoàn thành", "canceled": "Đã huỷ",
	},
	"en": {
		"backlog": "Backlog", "todo": "To do", "in_progress": "In progress",
		"review": "In review", "done": "Done", "canceled": "Canceled",
	},
}

func lookup(table map[string]map[string]string, locale, key string) string {
	locale = Normalize(locale)
	if v, ok := table[locale][key]; ok {
		return v
	}
	if v, ok := table[Default][key]; ok {
		return T(locale, v)
	}
	return key
}

// WorkspaceRoleLabel localizes a workspace role value (holder/admin/member).
func WorkspaceRoleLabel(locale, role string) string { return lookup(workspaceRole, locale, role) }

// ProjectRoleLabel localizes a project role value.
func ProjectRoleLabel(locale, role string) string { return lookup(projectRole, locale, role) }

// TaskStatusLabel localizes a task status value.
func TaskStatusLabel(locale, status string) string { return lookup(taskStatus, locale, status) }
