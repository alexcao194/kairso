package admin

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/buildinfo"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/logger"
	"github.com/alexcao194/kairso/pkg/pagination"
)

var (
	ErrNotAdmin       = httpx.Forbidden("Chỉ quản trị viên hệ thống mới được dùng chức năng này")
	ErrSelf           = errors.New("Không thể thực hiện thao tác này với chính tài khoản của bạn")
	ErrLastAdmin      = errors.New("Phải còn ít nhất một quản trị viên hệ thống đang hoạt động")
	ErrOwnsWorkspaces = errors.New("Người này đang sở hữu workspace, hãy chuyển quyền sở hữu trước khi xoá")
	ErrInvalid        = errors.New("Dữ liệu không hợp lệ")
)

// Pinger checks object storage.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Service is the instance-admin feature, and also the gate and policy other features ask.
type Service interface {
	// Gate and policy used by auth, the middleware and other features.
	Active(ctx context.Context, userID string) bool
	IsAdmin(ctx context.Context, userID string) bool
	// IsOwner is an admin whose email is in ADMIN_EMAILS (set by whoever runs the server, not in the UI).
	IsOwner(ctx context.Context, userID string) bool
	CheckSignup(ctx context.Context, email string, verified bool) error
	AfterLogin(ctx context.Context, userID, email string, verified bool) error
	CheckCreateWorkspace(ctx context.Context, userID string) error

	Instance(ctx context.Context, userID string) (*InstanceInfoResponse, error)
	Overview(ctx context.Context) (*AdminOverviewResponse, error)
	System(ctx context.Context) (*AdminSystemResponse, error)
	GetSettings(ctx context.Context) (*AdminSettingsResponse, error)
	UpdateSettings(ctx context.Context, actorID string, req AdminUpdateSettingsRequest) (*AdminSettingsResponse, error)

	ListUsers(ctx context.Context, q, status string, params pagination.Params) (pagination.Response[AdminUserResponse], error)
	GetUser(ctx context.Context, userID string) (*AdminUserDetailResponse, error)
	UpdateUser(ctx context.Context, actorID, userID string, req AdminUpdateUserRequest) (*AdminUserDetailResponse, error)
	DeleteUser(ctx context.Context, actorID, userID string) error

	ListWorkspaces(ctx context.Context, q string, params pagination.Params) (pagination.Response[AdminWorkspaceResponse], error)
	UpdateWorkspace(ctx context.Context, actorID, workspaceID string, req AdminUpdateWorkspaceRequest) error
	TransferWorkspace(ctx context.Context, actorID, workspaceID, userID string) error
	DeleteWorkspace(ctx context.Context, actorID, workspaceID string) error

	ListAudit(ctx context.Context, params pagination.Params) (pagination.Response[AdminAuditEntry], error)
}

type gateEntry struct {
	active, admin bool
	at            time.Time
}

type service struct {
	repo      Repository
	cfg       *config.AppConfig
	storage   Pinger
	push      bool
	startedAt time.Time
	logDir    string

	mu       sync.Mutex
	cache    map[string]gateEntry
	releases *releaseChecker
}

const gateTTL = 30 * time.Second

func NewService(repo Repository, cfg *config.AppConfig, storage Pinger, pushConfigured bool) Service {
	return &service{
		repo: repo, cfg: cfg, storage: storage, push: pushConfigured,
		startedAt: time.Now(), logDir: logger.DefaultDir,
		cache: map[string]gateEntry{}, releases: newReleaseChecker(),
	}
}

// ---------- gate ----------

func (s *service) state(ctx context.Context, userID string) gateEntry {
	s.mu.Lock()
	e, ok := s.cache[userID]
	s.mu.Unlock()
	if ok && time.Since(e.at) < gateTTL {
		return e
	}
	row, err := s.repo.UserState(ctx, userID)
	switch {
	case errors.Is(err, ErrNotFound):
		e = gateEntry{active: false, at: time.Now()}
	case err != nil:
		// Database trouble: don't lock everyone out, and don't cache the guess.
		slog.Warn("admin gate: cannot read user state", "user_id", userID, "error", err)
		return gateEntry{active: true}
	default:
		e = gateEntry{active: !row.DisabledAt.Valid, admin: row.IsInstanceAdmin && !row.DisabledAt.Valid, at: time.Now()}
	}
	s.mu.Lock()
	s.cache[userID] = e
	s.mu.Unlock()
	return e
}

func (s *service) forget(userID string) {
	s.mu.Lock()
	delete(s.cache, userID)
	s.mu.Unlock()
}

func (s *service) Active(ctx context.Context, userID string) bool { return s.state(ctx, userID).active }

func (s *service) IsAdmin(ctx context.Context, userID string) bool { return s.state(ctx, userID).admin }

func (s *service) IsOwner(ctx context.Context, userID string) bool {
	if !s.IsAdmin(ctx, userID) {
		return false
	}
	row, err := s.repo.UserState(ctx, userID)
	return err == nil && s.isEnvAdmin(row.Email.String)
}

// ---------- auth policy ----------

func (s *service) isEnvAdmin(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	return email != "" && slices.Contains(s.cfg.AdminEmails, email)
}

// CheckSignup decides whether a new account may be created for this email. Only a verified email
// counts for ADMIN_EMAILS and the allow lists, otherwise anyone could type someone else's address.
func (s *service) CheckSignup(ctx context.Context, email string, verified bool) error {
	if !verified {
		email = ""
	}
	if s.isEnvAdmin(email) {
		return nil
	}
	set, err := s.repo.Settings(ctx)
	if err != nil {
		return err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	switch set.SignupMode {
	case SignupClosed:
		return httpx.Forbidden("Máy chủ này đang tạm đóng đăng ký tài khoản mới")
	case SignupRestricted:
		if email != "" {
			if slices.Contains(set.AllowedEmails, email) {
				return nil
			}
			if at := strings.LastIndex(email, "@"); at >= 0 && slices.Contains(set.AllowedDomains, email[at+1:]) {
				return nil
			}
		}
		return httpx.Forbidden("Email này không được phép đăng ký trên máy chủ này")
	}
	return nil
}

// AfterLogin refuses disabled accounts and makes the first user (or an ADMIN_EMAILS user) an admin.
func (s *service) AfterLogin(ctx context.Context, userID, email string, verified bool) error {
	if !verified {
		email = ""
	}
	s.forget(userID)
	row, err := s.repo.UserState(ctx, userID)
	if err != nil {
		return err
	}
	if row.DisabledAt.Valid {
		return httpx.Forbidden("Tài khoản đã bị quản trị viên khoá")
	}
	if row.IsInstanceAdmin {
		return nil
	}
	promote := s.isEnvAdmin(email)
	reason := "admin_emails"
	if !promote {
		n, err := s.repo.CountAdmins(ctx)
		if err != nil {
			return err
		}
		promote, reason = n == 0, "first_user"
	}
	if !promote {
		return nil
	}
	if err := s.repo.SetAdmin(ctx, userID, true); err != nil {
		return err
	}
	s.forget(userID)
	_ = s.repo.Audit(ctx, userID, "admin.bootstrap", "user", userID, map[string]any{"reason": reason})
	return nil
}

// CheckCreateWorkspace enforces max_workspaces_per_user (admins are exempt).
func (s *service) CheckCreateWorkspace(ctx context.Context, userID string) error {
	set, err := s.repo.Settings(ctx)
	if err != nil || set.MaxWorkspacesPerUser <= 0 || s.IsAdmin(ctx, userID) {
		return nil
	}
	n, err := s.repo.CountWorkspacesHeld(ctx, userID)
	if err != nil {
		return nil
	}
	if n >= int(set.MaxWorkspacesPerUser) {
		return httpx.Forbidden(fmt.Sprintf("Mỗi tài khoản chỉ được tạo tối đa %d workspace trên máy chủ này", set.MaxWorkspacesPerUser))
	}
	return nil
}

// ---------- read ----------

func (s *service) Instance(ctx context.Context, userID string) (*InstanceInfoResponse, error) {
	set, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return &InstanceInfoResponse{
		Name: set.InstanceName, Announcement: set.Announcement, AnnouncementLevel: set.AnnouncementLevel,
		IsAdmin: s.IsAdmin(ctx, userID), Version: buildinfo.Version,
		Fleet: s.cfg.TelemetryCollector && s.IsOwner(ctx, userID),
	}, nil
}

func (s *service) Overview(ctx context.Context) (*AdminOverviewResponse, error) {
	c, err := s.repo.Counts(ctx)
	if err != nil {
		return nil, err
	}
	growth, err := s.repo.WeeklyGrowth(ctx, 12)
	if err != nil {
		return nil, err
	}
	wh, err := s.repo.WebhookFailures(ctx)
	if err != nil {
		return nil, err
	}
	resp := overviewResponse(c, wh, growth)
	return &resp, nil
}

func (s *service) GetSettings(ctx context.Context) (*AdminSettingsResponse, error) {
	set, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	resp := settingsResponse(set, s.cfg.AdminEmails)
	return &resp, nil
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func cleanList(in []string, trimPrefix string, valid func(string) bool) ([]string, error) {
	out := []string{}
	for _, v := range in {
		v = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), trimPrefix)
		if v == "" || slices.Contains(out, v) {
			continue
		}
		if !valid(v) {
			return nil, fmt.Errorf("%w: %q", ErrInvalid, v)
		}
		out = append(out, v)
	}
	return out, nil
}

func normalizeSettings(req *AdminUpdateSettingsRequest) error {
	req.InstanceName = strings.TrimSpace(req.InstanceName)
	if req.InstanceName == "" || len([]rune(req.InstanceName)) > 120 {
		return fmt.Errorf("%w: tên máy chủ phải có 1–120 ký tự", ErrInvalid)
	}
	if !slices.Contains([]string{SignupOpen, SignupRestricted, SignupClosed}, req.SignupMode) {
		return fmt.Errorf("%w: chế độ đăng ký", ErrInvalid)
	}
	if req.AnnouncementLevel == "" {
		req.AnnouncementLevel = "info"
	}
	if !slices.Contains([]string{"info", "warning", "danger"}, req.AnnouncementLevel) {
		return fmt.Errorf("%w: mức thông báo", ErrInvalid)
	}
	req.Announcement = strings.TrimSpace(req.Announcement)
	if len([]rune(req.Announcement)) > 500 {
		return fmt.Errorf("%w: thông báo tối đa 500 ký tự", ErrInvalid)
	}
	if req.MaxWorkspacesPerUser < 0 || req.MaxWorkspacesPerUser > 10000 {
		return fmt.Errorf("%w: số workspace tối đa", ErrInvalid)
	}
	var err error
	if req.AllowedDomains, err = cleanList(req.AllowedDomains, "@", domainRe.MatchString); err != nil {
		return err
	}
	if req.AllowedEmails, err = cleanList(req.AllowedEmails, "", func(v string) bool {
		at := strings.Index(v, "@")
		return at > 0 && at < len(v)-1 && !strings.ContainsAny(v, " ,;")
	}); err != nil {
		return err
	}
	if req.SignupMode == SignupRestricted && len(req.AllowedDomains) == 0 && len(req.AllowedEmails) == 0 {
		return fmt.Errorf("%w: chế độ giới hạn cần ít nhất một tên miền hoặc email", ErrInvalid)
	}
	return nil
}

func (s *service) UpdateSettings(ctx context.Context, actorID string, req AdminUpdateSettingsRequest) (*AdminSettingsResponse, error) {
	if err := normalizeSettings(&req); err != nil {
		return nil, err
	}
	var out AdminSettingsResponse
	err := s.repo.ExecTx(ctx, func(r Repository) error {
		before, err := r.Settings(ctx)
		if err != nil {
			return err
		}
		set, err := r.UpdateSettings(ctx, actorID, req)
		if err != nil {
			return err
		}
		out = settingsResponse(set, s.cfg.AdminEmails)
		return r.Audit(ctx, actorID, "settings.update", "instance", "", settingsDiff(before, set))
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------- users ----------

func (s *service) ListUsers(ctx context.Context, q, status string, params pagination.Params) (pagination.Response[AdminUserResponse], error) {
	if !slices.Contains([]string{"", "admin", "disabled", "active"}, status) {
		status = ""
	}
	rows, err := s.repo.ListUsers(ctx, strings.TrimSpace(q), status, params.LimitWithMore(), params.Offset())
	if err != nil {
		return pagination.Response[AdminUserResponse]{}, err
	}
	hasMore := pagination.Process(&rows, params.Limit)
	items := make([]AdminUserResponse, 0, len(rows))
	for _, r := range rows {
		items = append(items, adminUserResponse(r))
	}
	return pagination.NewResponse(items, hasMore, params.Page, params.Limit), nil
}

func (s *service) GetUser(ctx context.Context, userID string) (*AdminUserDetailResponse, error) {
	row, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	ws, err := s.repo.UserWorkspaces(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &AdminUserDetailResponse{AdminUserResponse: adminUserResponse(row), WorkspaceList: userWorkspaces(ws)}, nil
}

func (s *service) UpdateUser(ctx context.Context, actorID, userID string, req AdminUpdateUserRequest) (*AdminUserDetailResponse, error) {
	if actorID == userID && ((req.Disabled != nil && *req.Disabled) || (req.IsAdmin != nil && !*req.IsAdmin)) {
		return nil, ErrSelf
	}
	err := s.repo.ExecTx(ctx, func(r Repository) error {
		st, err := r.UserState(ctx, userID)
		if err != nil {
			return err
		}
		removesAdmin := st.IsInstanceAdmin && !st.DisabledAt.Valid &&
			((req.Disabled != nil && *req.Disabled) || (req.IsAdmin != nil && !*req.IsAdmin))
		if removesAdmin {
			n, err := r.CountAdmins(ctx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastAdmin
			}
		}
		if req.Disabled != nil && *req.Disabled != st.DisabledAt.Valid {
			if err := r.SetUserDisabled(ctx, userID, *req.Disabled); err != nil {
				return err
			}
			action := "user.enable"
			if *req.Disabled {
				action = "user.disable"
				if err := r.RevokeAPIKeys(ctx, userID); err != nil {
					return err
				}
			}
			if err := r.Audit(ctx, actorID, action, "user", userID, map[string]any{"email": st.Email.String}); err != nil {
				return err
			}
		}
		if req.IsAdmin != nil && *req.IsAdmin != st.IsInstanceAdmin {
			if err := r.SetAdmin(ctx, userID, *req.IsAdmin); err != nil {
				return err
			}
			action := "user.demote"
			if *req.IsAdmin {
				action = "user.promote"
			}
			if err := r.Audit(ctx, actorID, action, "user", userID, map[string]any{"email": st.Email.String}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.forget(userID)
	return s.GetUser(ctx, userID)
}

func (s *service) DeleteUser(ctx context.Context, actorID, userID string) error {
	if actorID == userID {
		return ErrSelf
	}
	err := s.repo.ExecTx(ctx, func(r Repository) error {
		st, err := r.UserState(ctx, userID)
		if err != nil {
			return err
		}
		held, err := r.CountWorkspacesHeld(ctx, userID)
		if err != nil {
			return err
		}
		if held > 0 {
			return ErrOwnsWorkspaces
		}
		if st.IsInstanceAdmin && !st.DisabledAt.Valid {
			n, err := r.CountAdmins(ctx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastAdmin
			}
		}
		if err := r.RevokeAPIKeys(ctx, userID); err != nil {
			return err
		}
		if err := r.SoftDeleteUser(ctx, userID); err != nil {
			return err
		}
		return r.Audit(ctx, actorID, "user.delete", "user", userID, map[string]any{"email": st.Email.String})
	})
	if err != nil {
		return err
	}
	s.forget(userID)
	return nil
}

// ---------- workspaces ----------

func (s *service) ListWorkspaces(ctx context.Context, q string, params pagination.Params) (pagination.Response[AdminWorkspaceResponse], error) {
	rows, err := s.repo.ListWorkspaces(ctx, strings.TrimSpace(q), params.LimitWithMore(), params.Offset())
	if err != nil {
		return pagination.Response[AdminWorkspaceResponse]{}, err
	}
	hasMore := pagination.Process(&rows, params.Limit)
	items := make([]AdminWorkspaceResponse, 0, len(rows))
	for _, r := range rows {
		items = append(items, adminWorkspaceResponse(r))
	}
	return pagination.NewResponse(items, hasMore, params.Page, params.Limit), nil
}

func (s *service) UpdateWorkspace(ctx context.Context, actorID, workspaceID string, req AdminUpdateWorkspaceRequest) error {
	if req.Disabled == nil {
		return nil
	}
	return s.repo.ExecTx(ctx, func(r Repository) error {
		ws, err := r.GetWorkspace(ctx, workspaceID)
		if err != nil {
			return err
		}
		if *req.Disabled == ws.DisabledAt.Valid {
			return nil
		}
		if err := r.SetWorkspaceDisabled(ctx, workspaceID, *req.Disabled); err != nil {
			return err
		}
		action := "workspace.enable"
		if *req.Disabled {
			action = "workspace.disable"
		}
		return r.Audit(ctx, actorID, action, "workspace", workspaceID, map[string]any{"name": ws.Name})
	})
}

func (s *service) TransferWorkspace(ctx context.Context, actorID, workspaceID, userID string) error {
	return s.repo.ExecTx(ctx, func(r Repository) error {
		ws, err := r.GetWorkspace(ctx, workspaceID)
		if err != nil {
			return err
		}
		st, err := r.UserState(ctx, userID)
		if err != nil {
			return err
		}
		if st.DisabledAt.Valid {
			return fmt.Errorf("%w: không thể chuyển cho tài khoản đang bị khoá", ErrInvalid)
		}
		if err := r.TransferWorkspace(ctx, workspaceID, userID); err != nil {
			return err
		}
		return r.Audit(ctx, actorID, "workspace.transfer", "workspace", workspaceID,
			map[string]any{"name": ws.Name, "newOwnerId": userID, "newOwnerEmail": st.Email.String})
	})
}

func (s *service) DeleteWorkspace(ctx context.Context, actorID, workspaceID string) error {
	return s.repo.ExecTx(ctx, func(r Repository) error {
		ws, err := r.GetWorkspace(ctx, workspaceID)
		if err != nil {
			return err
		}
		if err := r.SoftDeleteWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		return r.Audit(ctx, actorID, "workspace.delete", "workspace", workspaceID, map[string]any{"name": ws.Name})
	})
}

// ---------- audit ----------

func (s *service) ListAudit(ctx context.Context, params pagination.Params) (pagination.Response[AdminAuditEntry], error) {
	rows, err := s.repo.ListAudit(ctx, params.LimitWithMore(), params.Offset())
	if err != nil {
		return pagination.Response[AdminAuditEntry]{}, err
	}
	hasMore := pagination.Process(&rows, params.Limit)
	items := make([]AdminAuditEntry, 0, len(rows))
	for _, r := range rows {
		items = append(items, auditEntry(r))
	}
	return pagination.NewResponse(items, hasMore, params.Page, params.Limit), nil
}

// ---------- system ----------

func timed(name string, fn func() error) AdminCheck {
	start := time.Now()
	err := fn()
	c := AdminCheck{Name: name, OK: err == nil, LatencyMs: time.Since(start).Milliseconds()}
	if err != nil {
		c.Detail = err.Error()
	}
	return c
}

func (s *service) System(ctx context.Context) (*AdminSystemResponse, error) {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	checks := []AdminCheck{timed("database", func() error { return s.repo.Ping(pingCtx) })}
	if s.storage != nil {
		checks = append(checks, timed("storage", func() error { return s.storage.Ping(pingCtx) }))
	} else {
		checks = append(checks, AdminCheck{Name: "storage", OK: false, Detail: "MinIO chưa được cấu hình"})
	}
	push := AdminCheck{Name: "push", OK: s.push}
	if !s.push {
		push.Detail = "Chưa cấu hình Firebase nên không gửi được thông báo đẩy"
	}
	checks = append(checks, push)
	adm := AdminCheck{Name: "adminEmails", OK: len(s.cfg.AdminEmails) > 0}
	if !adm.OK {
		adm.Detail = "ADMIN_EMAILS trống: người đăng nhập đầu tiên đã trở thành quản trị viên"
	}
	checks = append(checks, adm)

	version, err := s.repo.MigrationVersion(ctx)
	if err != nil {
		slog.Warn("admin system: cannot read migration version", "error", err)
	}
	resp := &AdminSystemResponse{
		Version: buildinfo.Version, GoVersion: runtime.Version(), StartedAt: s.startedAt,
		MigrationVersion: version, Checks: checks, RecentLogs: s.recentLogs(100),
	}
	if latest, err := s.releases.latest(ctx); err != nil {
		resp.UpdateError = err.Error()
	} else {
		resp.LatestVersion = latest
		// A dev build has no version to compare against.
		resp.UpdateAvailable = parseSemver(buildinfo.Version) != nil && newerVersion(latest, buildinfo.Version)
	}
	return resp, nil
}

var (
	logLevelRe = regexp.MustCompile(`\blevel=(WARN|ERROR)\b`)
	logTimeRe  = regexp.MustCompile(`^time=(\S+)`)
	logMsgRe   = regexp.MustCompile(`\bmsg=("(?:[^"\\]|\\.)*"|\S+)`)
)

// recentLogs returns the newest WARN/ERROR lines from today's and yesterday's log files.
func (s *service) recentLogs(max int) []AdminLogEntry {
	out := []AdminLogEntry{}
	now := time.Now()
	for _, day := range []time.Time{now, now.AddDate(0, 0, -1)} {
		path := filepath.Join(s.logDir, fmt.Sprintf("%s-%s.txt", logger.DefaultPrefix, day.Format("2006-01-02")))
		lines := tailMatching(path, max-len(out))
		for i := len(lines) - 1; i >= 0; i-- {
			out = append(out, parseLogLine(lines[i]))
		}
		if len(out) >= max {
			break
		}
	}
	return out
}

// tailMatching reads at most the last 4 MB of a file and keeps the last n WARN/ERROR lines.
func tailMatching(path string, n int) []string {
	if n <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const window = 4 << 20
	if st, err := f.Stat(); err == nil && st.Size() > window {
		_, _ = f.Seek(st.Size()-window, io.SeekStart)
	}
	var keep []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if logLevelRe.MatchString(line) {
			keep = append(keep, line)
			if len(keep) > n {
				keep = keep[1:]
			}
		}
	}
	return keep
}

func parseLogLine(line string) AdminLogEntry {
	e := AdminLogEntry{Raw: line}
	if len(e.Raw) > 2000 {
		e.Raw = e.Raw[:2000] + "…"
	}
	if m := logTimeRe.FindStringSubmatch(line); m != nil {
		e.Time = m[1]
	}
	if m := logLevelRe.FindStringSubmatch(line); m != nil {
		e.Level = m[1]
	}
	if m := logMsgRe.FindStringSubmatch(line); m != nil {
		e.Message = strings.Trim(m[1], `"`)
	}
	return e
}

func settingsDiff(a, b database.InstanceSetting) map[string]any {
	d := map[string]any{}
	if a.InstanceName != b.InstanceName {
		d["instanceName"] = b.InstanceName
	}
	if a.SignupMode != b.SignupMode {
		d["signupMode"] = b.SignupMode
	}
	if !slices.Equal(a.AllowedDomains, b.AllowedDomains) {
		d["allowedDomains"] = b.AllowedDomains
	}
	if !slices.Equal(a.AllowedEmails, b.AllowedEmails) {
		d["allowedEmails"] = b.AllowedEmails
	}
	if a.MaxWorkspacesPerUser != b.MaxWorkspacesPerUser {
		d["maxWorkspacesPerUser"] = b.MaxWorkspacesPerUser
	}
	if a.Announcement != b.Announcement || a.AnnouncementLevel != b.AnnouncementLevel {
		d["announcement"] = b.Announcement
		d["announcementLevel"] = b.AnnouncementLevel
	}
	return d
}
