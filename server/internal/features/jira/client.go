package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// maxIssues caps one import, to keep the read issues (held in the database until the import
// runs) a reasonable size.
const maxIssues = 20000

// maxAttachmentBytes skips larger attachments rather than holding the import on them.
const maxAttachmentBytes = 100 << 20

var errBlockedAddress = errors.New("địa chỉ Jira trỏ vào mạng nội bộ, máy chủ không được phép gọi tới")

// Credentials for the Jira REST API. Jira Cloud: the account email and an API token
// (id.atlassian.com → Security → API tokens). Jira Server/Data Center: a personal access token,
// with Email left empty.
type Credentials struct {
	BaseURL string
	Email   string
	Token   string
}

type client struct {
	base  string
	email string
	token string
	http  *http.Client

	fields fieldIDs
}

// fieldIDs are the IDs of the custom fields a site uses for agile data; they differ per site.
type fieldIDs struct {
	Sprint      string
	EpicLink    string
	EpicName    string
	StoryPoints []string
	StartDate   string
}

func isPublicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	return !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// newHTTPClient checks the resolved address at connect time unless allowPrivate (self-hosted
// servers reaching a Jira on their own network), so neither the URL nor a redirect nor DNS can
// make the server call its internal services.
func newHTTPClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !isPublicAddr(ip) {
				return errBlockedAddress
			}
			return nil
		}
	}
	return &http.Client{
		Timeout: 5 * time.Minute, // attachments; API calls carry their own deadline
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			MaxIdleConnsPerHost:   4,
			IdleConnTimeout:       60 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("quá nhiều lần chuyển hướng")
			}
			return nil
		},
	}
}

var reSitePath = regexp.MustCompile(`(?i)/(browse|secure|projects|issues|rest|jira/software|jira/core|jira/servicedesk|plugins|login\.jsp|dashboard)(/|\.|$|\?).*$`)

// NormalizeBaseURL turns whatever the user pasted (a board or issue link) into the site's base
// URL: https://acme.atlassian.net, or https://jira.acme.com/jira for a server with a context path.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("Nhập địa chỉ Jira")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("Địa chỉ Jira không hợp lệ")
	}
	p := u.Path
	if strings.HasSuffix(strings.ToLower(u.Hostname()), ".atlassian.net") {
		p = ""
	}
	p = strings.TrimRight(reSitePath.ReplaceAllString(p, ""), "/")
	return u.Scheme + "://" + u.Host + p, nil
}

func newClient(c Credentials, allowPrivate bool) (*client, error) {
	base, err := NormalizeBaseURL(c.BaseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Token) == "" {
		return nil, errors.New("Nhập API token")
	}
	return &client{
		base:  base,
		email: strings.TrimSpace(c.Email),
		token: strings.TrimSpace(c.Token),
		http:  newHTTPClient(allowPrivate),
	}, nil
}

func (c *client) authorize(req *http.Request) {
	if c.email != "" {
		req.SetBasicAuth(c.email, c.token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
}

type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return e.Msg }

// jiraMessage pulls Jira's own error text out of an error response.
func jiraMessage(body []byte) string {
	var e struct {
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
		Message       string            `json:"message"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	msgs := append([]string{}, e.ErrorMessages...)
	for k, v := range e.Errors {
		msgs = append(msgs, k+": "+v)
	}
	if e.Message != "" {
		msgs = append(msgs, e.Message)
	}
	return strings.Join(msgs, "; ")
}

// do sends one API request and decodes the JSON answer into out. Rate limits are waited out.
func (c *client) do(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, method, c.base+path, bytes.NewReader(payload))
		if err != nil {
			cancel()
			return err
		}
		c.authorize(req)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			cancel()
			if errors.Is(err, errBlockedAddress) {
				return errBlockedAddress
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("Không kết nối được tới Jira (%s): %v", c.base, unwrapNetErr(err))
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		cancel()
		if err != nil {
			return fmt.Errorf("Lỗi đọc phản hồi của Jira: %v", err)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 5 {
			wait := 5 * time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s < 120 {
				wait = time.Duration(s) * time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		if resp.StatusCode >= 300 {
			msg := jiraMessage(data)
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				return &apiError{resp.StatusCode, "Jira từ chối đăng nhập: kiểm tra email và API token"}
			case http.StatusForbidden:
				if msg == "" {
					msg = "tài khoản không có quyền"
				}
				return &apiError{resp.StatusCode, "Jira từ chối truy cập: " + msg}
			case http.StatusNotFound:
				return &apiError{resp.StatusCode, fmt.Sprintf("Không tìm thấy trên Jira (%s). Kiểm tra lại địa chỉ", path)}
			}
			if msg == "" {
				msg = http.StatusText(resp.StatusCode)
			}
			return &apiError{resp.StatusCode, fmt.Sprintf("Jira trả lỗi %d: %s", resp.StatusCode, msg)}
		}
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return errors.New("Phản hồi không phải của Jira REST API. Kiểm tra lại địa chỉ Jira")
		}
		return nil
	}
}

func unwrapNetErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

type jiraUser struct {
	AccountID    string `json:"accountId"`
	Name         string `json:"name"`
	Key          string `json:"key"`
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
}

func (u *jiraUser) person() *Person {
	if u == nil {
		return nil
	}
	id := u.AccountID
	if id == "" {
		id = u.Name
	}
	if id == "" {
		id = u.Key
	}
	return newPerson(id, u.DisplayName, u.EmailAddress)
}

// Check signs in and returns who the credentials belong to.
func (c *client) Check(ctx context.Context) (string, error) {
	var me jiraUser
	if err := c.do(ctx, http.MethodGet, "/rest/api/2/myself", nil, &me); err != nil {
		return "", err
	}
	name := me.DisplayName
	if name == "" {
		name = me.EmailAddress
	}
	return name, nil
}

// loadFields finds the site's custom field IDs for sprint, epic, story points and start date.
func (c *client) loadFields(ctx context.Context) error {
	var fields []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Custom bool   `json:"custom"`
		Schema struct {
			Type   string `json:"type"`
			Custom string `json:"custom"`
		} `json:"schema"`
	}
	if err := c.do(ctx, http.MethodGet, "/rest/api/2/field", nil, &fields); err != nil {
		return err
	}
	for _, f := range fields {
		name := strings.ToLower(f.Name)
		switch {
		case f.Schema.Custom == "com.pyxis.greenhopper.jira:gh-sprint":
			c.fields.Sprint = f.ID
		case f.Schema.Custom == "com.pyxis.greenhopper.jira:gh-epic-link":
			c.fields.EpicLink = f.ID
		case f.Schema.Custom == "com.pyxis.greenhopper.jira:gh-epic-label":
			c.fields.EpicName = f.ID
		case f.Custom && (name == "story points" || name == "story point estimate"):
			c.fields.StoryPoints = append(c.fields.StoryPoints, f.ID)
		case f.Custom && name == "start date" && c.fields.StartDate == "":
			c.fields.StartDate = f.ID
		}
	}
	return nil
}

func (c *client) fieldList() []string {
	f := []string{
		"summary", "issuetype", "status", "resolution", "resolutiondate", "priority", "assignee", "reporter", "creator",
		"labels", "components", "fixVersions", "created", "updated", "duedate", "description", "parent",
		"comment", "attachment", "timeoriginalestimate",
	}
	for _, id := range append([]string{c.fields.Sprint, c.fields.EpicLink, c.fields.EpicName, c.fields.StartDate}, c.fields.StoryPoints...) {
		if id != "" {
			f = append(f, id)
		}
	}
	return f
}

var reProjectKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,49}$`)

// BuildJQL turns a project key into a JQL query; anything else is taken as JQL.
func BuildJQL(q string) (string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", errors.New("Nhập mã dự án Jira hoặc câu JQL")
	}
	if reProjectKey.MatchString(q) {
		return fmt.Sprintf(`project = "%s" ORDER BY created ASC`, strings.ToUpper(q)), nil
	}
	return q, nil
}

type rawIssue struct {
	ID     string                     `json:"id"`
	Key    string                     `json:"key"`
	Fields map[string]json.RawMessage `json:"fields"`
}

// Count asks Jira roughly how many issues the query matches; 0 when it cannot tell.
func (c *client) Count(ctx context.Context, jql string) int {
	var out struct {
		Count int `json:"count"`
	}
	if err := c.do(ctx, http.MethodPost, "/rest/api/2/search/approximate-count", map[string]any{"jql": jql}, &out); err == nil {
		return out.Count
	}
	var old struct {
		Total int `json:"total"`
	}
	if err := c.do(ctx, http.MethodPost, "/rest/api/2/search", map[string]any{"jql": jql, "maxResults": 0}, &old); err == nil {
		return old.Total
	}
	return 0
}

// Search reads every issue the JQL matches, calling progress after each page.
func (c *client) Search(ctx context.Context, jql string, progress func(read, total int)) ([]Issue, error) {
	if err := c.loadFields(ctx); err != nil {
		return nil, err
	}
	total := c.Count(ctx, jql)
	if total > maxIssues {
		return nil, fmt.Errorf("Câu truy vấn khớp %d issue, quá giới hạn %d của một lần nhập. Hãy chia nhỏ bằng JQL", total, maxIssues)
	}
	fields := c.fieldList()
	var raws []rawIssue

	// Jira Cloud's search (token paging); Server/Data Center only have the older startAt paging.
	legacy := false
	token := ""
	for {
		var page struct {
			Issues        []rawIssue `json:"issues"`
			NextPageToken string     `json:"nextPageToken"`
			IsLast        bool       `json:"isLast"`
			Total         int        `json:"total"`
		}
		var err error
		if !legacy {
			body := map[string]any{"jql": jql, "fields": fields, "maxResults": 100}
			if token != "" {
				body["nextPageToken"] = token
			}
			err = c.do(ctx, http.MethodPost, "/rest/api/2/search/jql", body, &page)
			var ae *apiError
			if err != nil && token == "" && errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed) {
				legacy = true
				continue
			}
		} else {
			err = c.do(ctx, http.MethodPost, "/rest/api/2/search", map[string]any{
				"jql": jql, "fields": fields, "maxResults": 100, "startAt": len(raws),
			}, &page)
			if page.Total > 0 {
				total = page.Total
			}
		}
		if err != nil {
			return nil, err
		}
		raws = append(raws, page.Issues...)
		if len(raws) > maxIssues {
			return nil, fmt.Errorf("Câu truy vấn khớp hơn %d issue, quá giới hạn của một lần nhập. Hãy chia nhỏ bằng JQL", maxIssues)
		}
		if total < len(raws) {
			total = len(raws)
		}
		if progress != nil {
			progress(len(raws), total)
		}
		if legacy {
			if len(page.Issues) == 0 || len(raws) >= page.Total {
				break
			}
		} else if page.IsLast || page.NextPageToken == "" || len(page.Issues) == 0 {
			break
		} else {
			token = page.NextPageToken
		}
	}

	names := map[string]string{}
	issues := make([]Issue, 0, len(raws))
	for _, r := range raws {
		is, err := c.convert(ctx, r, names)
		if err != nil {
			return nil, err
		}
		issues = append(issues, is)
	}
	// Mentions in descriptions name people found anywhere in the import.
	nameOf := func(id string) string { return names[id] }
	for i := range issues {
		issues[i].Description = wikiToMarkdown(issues[i].Description, nameOf)
		for j := range issues[i].Comments {
			issues[i].Comments[j].Body = wikiToMarkdown(issues[i].Comments[j].Body, nameOf)
		}
	}
	return issues, nil
}

func decodeField[T any](f map[string]json.RawMessage, id string) (T, bool) {
	var v T
	raw, ok := f[id]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return v, false
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, false
	}
	return v, true
}

type named struct {
	Name string `json:"name"`
}

type jiraComment struct {
	Author  *jiraUser `json:"author"`
	Body    string    `json:"body"`
	Created string    `json:"created"`
}

// convert maps an API issue to an Issue. Descriptions and comments stay in wiki markup here;
// Search converts them once every person's name is known.
func (c *client) convert(ctx context.Context, r rawIssue, names map[string]string) (Issue, error) {
	f := r.Fields
	is := Issue{Key: r.Key, ID: r.ID}
	is.Summary, _ = decodeField[string](f, "summary")
	is.Description, _ = decodeField[string](f, "description")
	if t, ok := decodeField[struct {
		Name    string `json:"name"`
		Subtask bool   `json:"subtask"`
	}](f, "issuetype"); ok {
		is.Type, is.Subtask = t.Name, t.Subtask
	}
	if s, ok := decodeField[struct {
		Name     string `json:"name"`
		Category struct {
			Key string `json:"key"`
		} `json:"statusCategory"`
	}](f, "status"); ok {
		is.Status, is.StatusCategory = s.Name, s.Category.Key
	}
	if v, ok := decodeField[named](f, "resolution"); ok {
		is.Resolution = v.Name
	}
	if v, ok := decodeField[named](f, "priority"); ok {
		is.Priority = v.Name
	}
	remember := func(u *jiraUser) *Person {
		p := u.person()
		if p != nil {
			names[p.Key] = p.Name
		}
		return p
	}
	if u, ok := decodeField[*jiraUser](f, "assignee"); ok {
		is.Assignee = remember(u)
	}
	if u, ok := decodeField[*jiraUser](f, "reporter"); ok {
		is.Reporter = remember(u)
	}
	if is.Reporter == nil {
		if u, ok := decodeField[*jiraUser](f, "creator"); ok {
			is.Reporter = remember(u)
		}
	}
	is.Labels, _ = decodeField[[]string](f, "labels")
	if cs, ok := decodeField[[]named](f, "components"); ok {
		for _, c := range cs {
			is.Components = append(is.Components, c.Name)
		}
	}
	if vs, ok := decodeField[[]struct {
		Name        string `json:"name"`
		Released    bool   `json:"released"`
		ReleaseDate string `json:"releaseDate"`
	}](f, "fixVersions"); ok {
		for _, v := range vs {
			is.FixVersions = append(is.FixVersions, Version{Name: v.Name, Released: v.Released, Date: parseJiraTime(v.ReleaseDate)})
		}
	}
	for field, dst := range map[string]**time.Time{"created": &is.Created, "updated": &is.Updated, "resolutiondate": &is.Resolved, "duedate": &is.Due} {
		if s, ok := decodeField[string](f, field); ok {
			*dst = parseJiraTime(s)
		}
	}
	if c.fields.StartDate != "" {
		if s, ok := decodeField[string](f, c.fields.StartDate); ok {
			is.Start = parseJiraTime(s)
		}
	}
	for _, id := range c.fields.StoryPoints {
		if v, ok := decodeField[float64](f, id); ok && v > 0 {
			is.StoryPoints = v
			break
		}
	}
	if v, ok := decodeField[int64](f, "timeoriginalestimate"); ok {
		is.EstimateSec = v
	}
	if p, ok := decodeField[struct {
		ID     string `json:"id"`
		Key    string `json:"key"`
		Fields struct {
			IssueType struct {
				Name    string `json:"name"`
				Subtask bool   `json:"subtask"`
			} `json:"issuetype"`
		} `json:"fields"`
	}](f, "parent"); ok {
		if (Issue{Type: p.Fields.IssueType.Name}).IsEpic() {
			is.EpicKey = p.Key
		} else {
			is.ParentKey = p.Key
		}
		is.ParentID = p.ID
	}
	if c.fields.EpicLink != "" {
		if v, ok := decodeField[string](f, c.fields.EpicLink); ok && v != "" {
			is.EpicKey = v
		}
	}
	if c.fields.EpicName != "" {
		is.EpicName, _ = decodeField[string](f, c.fields.EpicName)
	}
	if c.fields.Sprint != "" {
		is.Sprints = decodeSprints(f[c.fields.Sprint])
	}

	if cm, ok := decodeField[struct {
		Comments []jiraComment `json:"comments"`
		Total    int           `json:"total"`
	}](f, "comment"); ok {
		comments := cm.Comments
		// Search results carry only the first comments of busy issues.
		for len(comments) < cm.Total {
			var page struct {
				Comments []jiraComment `json:"comments"`
				Total    int           `json:"total"`
			}
			path := fmt.Sprintf("/rest/api/2/issue/%s/comment?startAt=%d&maxResults=100", url.PathEscape(r.Key), len(comments))
			if err := c.do(ctx, http.MethodGet, path, nil, &page); err != nil {
				return is, err
			}
			if len(page.Comments) == 0 {
				break
			}
			comments = append(comments, page.Comments...)
		}
		for _, jc := range comments {
			is.Comments = append(is.Comments, Comment{Author: remember(jc.Author), Created: parseJiraTime(jc.Created), Body: jc.Body})
		}
	}
	if atts, ok := decodeField[[]struct {
		Filename string    `json:"filename"`
		Content  string    `json:"content"`
		MimeType string    `json:"mimeType"`
		Size     int64     `json:"size"`
		Created  string    `json:"created"`
		Author   *jiraUser `json:"author"`
	}](f, "attachment"); ok {
		for _, a := range atts {
			is.Attachments = append(is.Attachments, Attachment{
				Name: a.Filename, URL: a.Content, MimeType: a.MimeType, Size: a.Size,
				Created: parseJiraTime(a.Created), Author: a.Author.person(),
			})
		}
	}
	return is, nil
}

var reLegacySprint = regexp.MustCompile(`(\w+)=([^,\]]*)`)

// decodeSprints reads the sprint field: objects on Jira Cloud and recent servers, strings like
// "com.atlassian.greenhopper.service.sprint.Sprint@1a[id=1,state=ACTIVE,name=Sprint 1,…]" on old ones.
func decodeSprints(raw json.RawMessage) []Sprint {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var objs []struct {
		Name      string `json:"name"`
		State     string `json:"state"`
		Goal      string `json:"goal"`
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	}
	var out []Sprint
	if json.Unmarshal(raw, &objs) == nil {
		for _, o := range objs {
			out = append(out, Sprint{Name: o.Name, State: strings.ToLower(o.State), Goal: o.Goal, Start: parseJiraTime(o.StartDate), End: parseJiraTime(o.EndDate)})
		}
		return out
	}
	var strs []string
	if json.Unmarshal(raw, &strs) == nil {
		for _, s := range strs {
			sp := Sprint{}
			for _, m := range reLegacySprint.FindAllStringSubmatch(s, -1) {
				v := m[2]
				if v == "<null>" {
					v = ""
				}
				switch m[1] {
				case "name":
					sp.Name = v
				case "state":
					sp.State = strings.ToLower(v)
				case "goal":
					sp.Goal = v
				case "startDate":
					sp.Start = parseJiraTime(v)
				case "endDate":
					sp.End = parseJiraTime(v)
				}
			}
			if sp.Name != "" {
				out = append(out, sp)
			}
		}
	}
	return out
}

// Download fetches an attachment. Jira Cloud answers with a redirect to its media store, which
// the client follows (dropping the Authorization header on the way, as Go does across hosts).
func (c *client) Download(ctx context.Context, rawURL string) (io.ReadCloser, int64, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, 0, "", errors.New("đường dẫn tệp không hợp lệ")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, "", err
	}
	// Only send the credentials to the Jira site itself.
	if base, _ := url.Parse(c.base); base != nil && strings.EqualFold(base.Host, u.Host) {
		c.authorize(req)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, "", unwrapNetErr(err)
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, 0, "", fmt.Errorf("Jira trả lỗi %d", resp.StatusCode)
	}
	if resp.ContentLength > maxAttachmentBytes {
		resp.Body.Close()
		return nil, 0, "", errors.New("tệp quá lớn")
	}
	return resp.Body, resp.ContentLength, resp.Header.Get("Content-Type"), nil
}
