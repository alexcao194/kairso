package admin

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// Sign-up policies.
const (
	SignupOpen       = "open"
	SignupRestricted = "restricted"
	SignupClosed     = "closed"
)

// ---------- instance (any signed-in user) ----------

// InstanceInfoResponse is what every signed-in user needs about the install.
type InstanceInfoResponse struct {
	Name              string `json:"name"`
	Announcement      string `json:"announcement"`
	AnnouncementLevel string `json:"announcementLevel" enums:"info,warning,danger"`
	IsAdmin           bool   `json:"isAdmin"`
	Version           string `json:"version"`
	// Fleet: this is the project's telemetry collector and the user may see the instance count.
	Fleet bool `json:"fleet"`
}

// ---------- settings ----------

type AdminSettingsResponse struct {
	InstanceName         string    `json:"instanceName"`
	SignupMode           string    `json:"signupMode" enums:"open,restricted,closed"`
	AllowedDomains       []string  `json:"allowedDomains"`
	AllowedEmails        []string  `json:"allowedEmails"`
	MaxWorkspacesPerUser int       `json:"maxWorkspacesPerUser"`
	Announcement         string    `json:"announcement"`
	AnnouncementLevel    string    `json:"announcementLevel" enums:"info,warning,danger"`
	AdminEmailsFromEnv   []string  `json:"adminEmailsFromEnv"`
	UpdatedAt            time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

type AdminUpdateSettingsRequest struct {
	InstanceName         string   `json:"instanceName"`
	SignupMode           string   `json:"signupMode" enums:"open,restricted,closed"`
	AllowedDomains       []string `json:"allowedDomains"`
	AllowedEmails        []string `json:"allowedEmails"`
	MaxWorkspacesPerUser int      `json:"maxWorkspacesPerUser"`
	Announcement         string   `json:"announcement"`
	AnnouncementLevel    string   `json:"announcementLevel" enums:"info,warning,danger"`
}

func settingsResponse(s database.InstanceSetting, envAdmins []string) AdminSettingsResponse {
	return AdminSettingsResponse{
		InstanceName:         s.InstanceName,
		SignupMode:           s.SignupMode,
		AllowedDomains:       nonNil(s.AllowedDomains),
		AllowedEmails:        nonNil(s.AllowedEmails),
		MaxWorkspacesPerUser: int(s.MaxWorkspacesPerUser),
		Announcement:         s.Announcement,
		AnnouncementLevel:    s.AnnouncementLevel,
		AdminEmailsFromEnv:   nonNil(envAdmins),
		UpdatedAt:            s.UpdatedAt.Time,
	}
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// ---------- overview ----------

type AdminOverviewResponse struct {
	Users              int                `json:"users"`
	DisabledUsers      int                `json:"disabledUsers"`
	Admins             int                `json:"admins"`
	Active7d           int                `json:"active7d"`
	Active30d          int                `json:"active30d"`
	Workspaces         int                `json:"workspaces"`
	DisabledWorkspaces int                `json:"disabledWorkspaces"`
	Projects           int                `json:"projects"`
	Tasks              int                `json:"tasks"`
	Tasks7d            int                `json:"tasks7d"`
	APIKeys            int                `json:"apiKeys"`
	StorageBytes       int64              `json:"storageBytes"`
	WebhookFailed24h   int                `json:"webhookFailed24h"`
	WebhookTotal24h    int                `json:"webhookTotal24h"`
	Growth             []AdminGrowthPoint `json:"growth"`
}

type AdminGrowthPoint struct {
	Week       time.Time `json:"week" swaggertype:"string" format:"date-time"`
	Users      int       `json:"users"`
	Workspaces int       `json:"workspaces"`
	Tasks      int       `json:"tasks"`
}

func overviewResponse(c database.AdminCountsRow, wh database.AdminWebhookFailuresRow, growth []database.AdminWeeklyGrowthRow) AdminOverviewResponse {
	points := make([]AdminGrowthPoint, 0, len(growth))
	for _, g := range growth {
		points = append(points, AdminGrowthPoint{Week: g.Week.Time, Users: int(g.Users), Workspaces: int(g.Workspaces), Tasks: int(g.Tasks)})
	}
	return AdminOverviewResponse{
		Users: int(c.Users), DisabledUsers: int(c.DisabledUsers), Admins: int(c.Admins),
		Active7d: int(c.Active7d), Active30d: int(c.Active30d),
		Workspaces: int(c.Workspaces), DisabledWorkspaces: int(c.DisabledWorkspaces),
		Projects: int(c.Projects), Tasks: int(c.Tasks), Tasks7d: int(c.Tasks7d),
		APIKeys: int(c.ApiKeys), StorageBytes: c.StorageBytes,
		WebhookFailed24h: int(wh.Failed24h), WebhookTotal24h: int(wh.Total24h),
		Growth: points,
	}
}

// ---------- users ----------

type AdminUserResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Alias    string `json:"alias"`
	Email    string `json:"email,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	Provider string `json:"provider"`
	// EmailVerified: the person proved this address (Google, or a link sent to it).
	EmailVerified bool       `json:"emailVerified"`
	HasPassword   bool       `json:"hasPassword"`
	IsAdmin       bool       `json:"isAdmin"`
	Disabled      bool       `json:"disabled"`
	DisabledAt    *time.Time `json:"disabledAt,omitempty" swaggertype:"string" format:"date-time"`
	CreatedAt     time.Time  `json:"createdAt" swaggertype:"string" format:"date-time"`
	LastSignInAt  *time.Time `json:"lastSignInAt,omitempty" swaggertype:"string" format:"date-time"`
	Workspaces    int        `json:"workspaces"`
}

type AdminUserWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type AdminUserDetailResponse struct {
	AdminUserResponse
	WorkspaceList []AdminUserWorkspace `json:"workspaceList"`
}

// AdminUpdateUserRequest changes only the fields that are set.
type AdminUpdateUserRequest struct {
	Name     *string `json:"name,omitempty"`
	Alias    *string `json:"alias,omitempty"`
	Email    *string `json:"email,omitempty"`
	Disabled *bool   `json:"disabled,omitempty"`
	IsAdmin  *bool   `json:"isAdmin,omitempty"`
}

type AdminCreateUserRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"isAdmin,omitempty"`
}

// AdminPasswordLinkResponse carries a one-time token for the web page /set-password#token=….
type AdminPasswordLinkResponse struct {
	UserID string `json:"userId"`
	Token  string `json:"token"`
	// Emailed: a link was also sent to the person's address.
	Emailed bool `json:"emailed"`
}

func adminUserResponse(r database.AdminListUsersRow) AdminUserResponse {
	return AdminUserResponse{
		ID: pgutil.UUIDToString(r.ID), Name: r.Name, Alias: r.Alias,
		Email: pgutil.Text(r.Email), Avatar: pgutil.Text(r.Avatar), Provider: r.FirebaseProvider,
		EmailVerified: r.EmailVerified, HasPassword: r.HasPassword,
		IsAdmin: r.IsInstanceAdmin, Disabled: r.DisabledAt.Valid, DisabledAt: pgutil.TimePtr(r.DisabledAt),
		CreatedAt: r.CreatedAt.Time, LastSignInAt: pgutil.TimePtr(r.LastSignInAt), Workspaces: int(r.Workspaces),
	}
}

func userWorkspaces(rows []database.AdminUserWorkspacesRow) []AdminUserWorkspace {
	out := make([]AdminUserWorkspace, 0, len(rows))
	for _, r := range rows {
		out = append(out, AdminUserWorkspace{ID: pgutil.UUIDToString(r.ID), Name: r.Name, Role: string(r.Role)})
	}
	return out
}

// ---------- workspaces ----------

type AdminWorkspaceResponse struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Avatar       string     `json:"avatar,omitempty"`
	CreatedAt    time.Time  `json:"createdAt" swaggertype:"string" format:"date-time"`
	Disabled     bool       `json:"disabled"`
	OwnerID      string     `json:"ownerId,omitempty"`
	OwnerName    string     `json:"ownerName,omitempty"`
	OwnerEmail   string     `json:"ownerEmail,omitempty"`
	Members      int        `json:"members"`
	Projects     int        `json:"projects"`
	Tasks        int        `json:"tasks"`
	LastActivity *time.Time `json:"lastActivity,omitempty" swaggertype:"string" format:"date-time"`
	StorageBytes int64      `json:"storageBytes"`
}

type AdminCreateWorkspaceRequest struct {
	Name           string `json:"name"`
	OwnerID        string `json:"ownerId"`
	WithSampleData bool   `json:"withSampleData,omitempty"`
}

type AdminUpdateWorkspaceRequest struct {
	Name     *string `json:"name,omitempty"`
	Disabled *bool   `json:"disabled,omitempty"`
}

type AdminTransferWorkspaceRequest struct {
	UserID string `json:"userId"`
}

func adminWorkspaceResponse(r database.AdminListWorkspacesRow) AdminWorkspaceResponse {
	return AdminWorkspaceResponse{
		ID: pgutil.UUIDToString(r.ID), Name: r.Name, Avatar: pgutil.Text(r.Avatar), CreatedAt: r.CreatedAt.Time,
		Disabled: r.DisabledAt.Valid, OwnerID: uuidOrEmpty(r.OwnerID), OwnerName: r.OwnerName, OwnerEmail: pgutil.Text(r.OwnerEmail),
		Members: int(r.Members), Projects: int(r.Projects), Tasks: int(r.Tasks),
		LastActivity: pgutil.TimePtr(r.LastActivity), StorageBytes: r.StorageBytes,
	}
}

func uuidOrEmpty(v pgtype.UUID) string {
	if !v.Valid {
		return ""
	}
	return pgutil.UUIDToString(v)
}

// ---------- audit ----------

type AdminAuditEntry struct {
	ID         string          `json:"id"`
	Action     string          `json:"action"`
	TargetType string          `json:"targetType"`
	TargetID   string          `json:"targetId,omitempty"`
	Detail     json.RawMessage `json:"detail" swaggertype:"object"`
	ActorID    string          `json:"actorId,omitempty"`
	ActorName  string          `json:"actorName,omitempty"`
	ActorAlias string          `json:"actorAlias,omitempty"`
	CreatedAt  time.Time       `json:"createdAt" swaggertype:"string" format:"date-time"`
}

func auditEntry(r database.AdminListAuditRow) AdminAuditEntry {
	e := AdminAuditEntry{
		ID: pgutil.UUIDToString(r.ID), Action: r.Action, TargetType: r.TargetType,
		Detail: json.RawMessage(r.Detail), ActorName: pgutil.Text(r.ActorName), ActorAlias: pgutil.Text(r.ActorAlias),
		CreatedAt: r.CreatedAt.Time,
	}
	if r.TargetID.Valid {
		e.TargetID = pgutil.UUIDToString(r.TargetID)
	}
	if r.ActorID.Valid {
		e.ActorID = pgutil.UUIDToString(r.ActorID)
	}
	if len(e.Detail) == 0 {
		e.Detail = json.RawMessage("{}")
	}
	return e
}

// ---------- system ----------

type AdminSystemResponse struct {
	Version          string          `json:"version"`
	GoVersion        string          `json:"goVersion"`
	StartedAt        time.Time       `json:"startedAt" swaggertype:"string" format:"date-time"`
	MigrationVersion int64           `json:"migrationVersion"`
	LatestVersion    string          `json:"latestVersion,omitempty"`
	UpdateAvailable  bool            `json:"updateAvailable"`
	UpdateError      string          `json:"updateError,omitempty"`
	Checks           []AdminCheck    `json:"checks"`
	RecentLogs       []AdminLogEntry `json:"recentLogs"`
}

// AdminCheck is the state of one dependency.
type AdminCheck struct {
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	Detail    string `json:"detail,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
}

// AdminLogEntry is one warning or error line from the server log.
type AdminLogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Raw     string `json:"raw"`
}
