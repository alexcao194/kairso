package gitint

import (
	"reflect"
	"testing"
)

func TestParseRepoURL(t *testing.T) {
	cases := []struct {
		in, base, path string
		provider       string
	}{
		{"https://gitlab.com/congty/website-ban-hang", "https://gitlab.com", "congty/website-ban-hang", "gitlab"},
		{"https://gitlab.com/congty/website-ban-hang.git", "https://gitlab.com", "congty/website-ban-hang", "gitlab"},
		{"https://gitlab.com/congty/website-ban-hang/", "https://gitlab.com", "congty/website-ban-hang", "gitlab"},
		{"https://gitlab.com/congty/website-ban-hang/-/tree/main", "https://gitlab.com", "congty/website-ban-hang", "gitlab"},
		{"git@gitlab.com:congty/website-ban-hang.git", "https://gitlab.com", "congty/website-ban-hang", "gitlab"},
		{"ssh://git@gitlab.congty.vn:2222/team/fe/website.git", "https://gitlab.congty.vn", "team/fe/website", "gitlab"},
		{"http://10.0.0.5:8080/team/repo", "http://10.0.0.5:8080", "team/repo", "gitlab"},
		{"  HTTPS://GitLab.com/Group/Repo  ", "https://gitlab.com", "Group/Repo", "gitlab"},
		{"https://github.com/congty/kairso", "https://github.com", "congty/kairso", "github"},
		{"https://github.com/congty/kairso.git", "https://github.com", "congty/kairso", "github"},
		{"https://www.github.com/congty/kairso/tree/main/web", "https://github.com", "congty/kairso", "github"},
		{"https://github.com/congty/kairso/pull/12", "https://github.com", "congty/kairso", "github"},
		{"git@github.com:congty/kairso.git", "https://github.com", "congty/kairso", "github"},
		{"ssh://git@github.com/congty/kairso.git", "https://github.com", "congty/kairso", "github"},
	}
	for _, c := range cases {
		ref, err := ParseRepoURL(c.in, "")
		if err != nil {
			t.Errorf("ParseRepoURL(%q) error: %v", c.in, err)
			continue
		}
		if ref.BaseURL != c.base || ref.Path != c.path || ref.Provider != c.provider {
			t.Errorf("ParseRepoURL(%q) = %+v; want %q, %q, %q", c.in, ref, c.base, c.path, c.provider)
		}
	}
}

func TestParseRepoURLRejects(t *testing.T) {
	for _, in := range []string{"", "gitlab.com", "https://gitlab.com/onlygroup", "ftp://gitlab.com/a/b", "git@gitlab.com:/a", "https://gitlab.com/a/b c"} {
		if _, err := ParseRepoURL(in, ""); err == nil {
			t.Errorf("ParseRepoURL(%q) should fail", in)
		}
	}
	if _, err := ParseRepoURL("https://github.com/onlyowner", ""); err == nil {
		t.Error("GitHub URL without repo should fail")
	}
	if _, err := ParseRepoURL("https://ghe.congty.vn/team/repo", "bitbucket"); err == nil {
		t.Error("unknown provider should fail")
	}
}

func TestParseRepoURLEnterprise(t *testing.T) {
	ref, err := ParseRepoURL("https://ghe.congty.vn/team/repo/tree/main", ProviderGitHub)
	if err != nil || ref.BaseURL != "https://ghe.congty.vn" || ref.Path != "team/repo" || ref.Provider != ProviderGitHub {
		t.Fatalf("enterprise = %+v, %v", ref, err)
	}
}

func TestTaskNumbers(t *testing.T) {
	got := TaskNumbers("WEBSITEBANHANG",
		"WEBSITEBANHANG-42 thêm layout giỏ hàng",
		"fix #websitebanhang-7, closes WebsiteBanHang-42",
		"websitebanhang-42-trang-gio-hang",
		"feature/websitebanhang-9",
		"XWEBSITEBANHANG-1 is another project",
		"WEBSITEBANHANG-12345678901 too long",
		"WEBSITEBANHANG-0",
	)
	want := []int{7, 9, 42}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TaskNumbers = %v, want %v", got, want)
	}
	if n := TaskNumbers("", "WEB-1"); n != nil {
		t.Fatalf("empty prefix should match nothing, got %v", n)
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("  subject line\n\nbody text"); got != "subject line" {
		t.Fatalf("firstLine = %q", got)
	}
}
