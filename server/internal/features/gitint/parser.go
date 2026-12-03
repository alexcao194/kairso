package gitint

import (
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var errBadRepoURL = errors.New("URL repo không hợp lệ. Dán URL clone dạng https://github.com/nhom/repo, https://gitlab.com/nhom/repo hoặc git@host:nhom/repo.git")

// Supported git hosts.
const (
	ProviderGitLab = "gitlab"
	ProviderGitHub = "github"
)

// ValidProvider reports whether p is a supported provider.
func ValidProvider(p string) bool { return p == ProviderGitLab || p == ProviderGitHub }

// scpLike matches the SSH shorthand git uses: [user@]host:group/repo(.git).
var scpLike = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9.-]+):([^/].*)$`)

// RepoRef is a repository on a git host.
type RepoRef struct {
	Provider string
	BaseURL  string // web address of the server, e.g. https://gitlab.com
	Path     string // owner/repo (GitHub) or group/sub/repo (GitLab)
}

// providerForHost guesses the provider from the server address: github.com is GitHub, anything
// else is taken as GitLab (gitlab.com or a self-hosted server). GitHub Enterprise needs the
// provider chosen explicitly.
func providerForHost(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err == nil {
		h := strings.ToLower(u.Hostname())
		if h == "github.com" || h == "www.github.com" {
			return ProviderGitHub
		}
	}
	return ProviderGitLab
}

// ParseRepoURL splits a clone URL into the server's web address and the repository path.
// It accepts https://host/group/repo(.git), ssh://git@host[:port]/group/repo.git and
// git@host:group/repo.git. SSH addresses map to https://host: a server whose SSH host differs
// from its web host, or that lives under a sub-path, needs the base URL entered by hand.
// provider may be empty, in which case it is guessed from the host.
func ParseRepoURL(raw, provider string) (RepoRef, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 1024 {
		return RepoRef{}, errBadRepoURL
	}
	var host, path string
	switch {
	case strings.Contains(raw, "://"):
		u, perr := url.Parse(raw)
		if perr != nil || u.Hostname() == "" {
			return RepoRef{}, errBadRepoURL
		}
		switch u.Scheme {
		case "http", "https":
			host = u.Scheme + "://" + u.Host
		case "ssh", "git+ssh":
			host = "https://" + u.Hostname()
		default:
			return RepoRef{}, errBadRepoURL
		}
		path = u.Path
	default:
		m := scpLike.FindStringSubmatch(raw)
		if m == nil {
			return RepoRef{}, errBadRepoURL
		}
		host, path = "https://"+m[1], m[2]
	}
	host = strings.ToLower(host)
	if strings.HasPrefix(host, "https://www.github.com") {
		host = "https://github.com"
	}
	if provider == "" {
		provider = providerForHost(host)
	}
	if !ValidProvider(provider) {
		return RepoRef{}, errors.New("Nhà cung cấp phải là gitlab hoặc github")
	}
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	if provider == ProviderGitHub {
		// GitHub repos are always owner/repo; links copied from the browser may go deeper
		// (…/repo/tree/main, …/repo/pull/3).
		if parts := strings.Split(path, "/"); len(parts) > 2 {
			path = strings.Join(parts[:2], "/")
		}
		path = strings.TrimSuffix(path, ".git")
	} else if i := strings.Index(path, "/-/"); i >= 0 {
		// GitLab links copied from the browser may point inside the repo: …/repo/-/tree/main.
		path = path[:i]
	}
	if !validRepoPath(path, provider) {
		return RepoRef{}, errBadRepoURL
	}
	return RepoRef{Provider: provider, BaseURL: host, Path: path}, nil
}

// NormalizeBaseURL validates a hand-entered server address and drops a trailing slash.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(raw) > 512 {
		return "", errors.New("Địa chỉ server Git phải bắt đầu bằng http:// hoặc https://")
	}
	return raw, nil
}

// NormalizeRepoPath validates a hand-entered "group/sub/repo" (GitLab) or "owner/repo" (GitHub) path.
func NormalizeRepoPath(raw, provider string) (string, error) {
	p := strings.TrimSuffix(strings.Trim(strings.TrimSpace(raw), "/"), ".git")
	if !validRepoPath(p, provider) {
		if provider == ProviderGitHub {
			return "", errors.New("Đường dẫn repo GitHub phải có dạng chu-so-huu/repo")
		}
		return "", errors.New("Đường dẫn repo phải có dạng nhom/repo")
	}
	return p, nil
}

var repoSegment = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)

func validRepoPath(p, provider string) bool {
	if len(p) > 512 {
		return false
	}
	parts := strings.Split(p, "/")
	if len(parts) < 2 || (provider == ProviderGitHub && len(parts) != 2) {
		return false
	}
	for _, s := range parts {
		if !repoSegment.MatchString(s) {
			return false
		}
	}
	return true
}

// TaskNumbers returns the distinct task sequence numbers mentioned as PREFIX-123 (optionally
// "#PREFIX-123", any case) in the texts, in ascending order. prefix is the project's task code
// prefix without the leading "#".
func TaskNumbers(prefix string, texts ...string) []int {
	if prefix == "" {
		return nil
	}
	re := regexp.MustCompile(`(?i)(?:^|[^a-z0-9])#?` + regexp.QuoteMeta(prefix) + `-([0-9]{1,9})\b`)
	seen := map[int]bool{}
	for _, t := range texts {
		for _, m := range re.FindAllStringSubmatch(t, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				seen[n] = true
			}
		}
	}
	out := make([]int, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

// branchName strips "refs/heads/" from a push ref.
func branchName(ref string) string {
	return strings.TrimPrefix(ref, "refs/heads/")
}

// firstLine is a commit's subject.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return truncate(strings.TrimSpace(s), 500)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
