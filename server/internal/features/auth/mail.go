package auth

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/alexcao194/kairso/internal/i18n"
)

// Mailer sends the sign-in emails. Without one, admins hand out the links instead.
type Mailer interface {
	Send(to, subject, body string) error
}

type mailText struct{ subject, body string }

var mailTexts = map[string]map[string]mailText{
	"vi": {
		purposeReset:  {"Đặt mật khẩu Kairso", "Chào %s,\n\nMở liên kết sau để đặt mật khẩu mới cho tài khoản Kairso của bạn (dùng được một lần, hết hạn sau %s):\n\n%s\n\nNếu bạn không yêu cầu, hãy bỏ qua email này."},
		purposeVerify: {"Xác nhận email Kairso", "Chào %s,\n\nMở liên kết sau để xác nhận đây là email của bạn (hết hạn sau %s):\n\n%s\n\nNếu bạn không tạo tài khoản Kairso, hãy bỏ qua email này."},
		purposeSignup: {"Hoàn tất đăng ký Kairso", "Chào %s,\n\nMở liên kết sau để đặt mật khẩu và hoàn tất đăng ký Kairso (dùng được một lần, hết hạn sau %s):\n\n%s\n\nNếu bạn không đăng ký, hãy bỏ qua email này."},
	},
	"en": {
		purposeReset:  {"Set your Kairso password", "Hi %s,\n\nOpen this link to set a new password for your Kairso account (works once, expires in %s):\n\n%s\n\nIf you didn't ask for this, ignore this email."},
		purposeVerify: {"Confirm your Kairso email", "Hi %s,\n\nOpen this link to confirm this is your email address (expires in %s):\n\n%s\n\nIf you didn't create a Kairso account, ignore this email."},
		purposeSignup: {"Finish signing up for Kairso", "Hi %s,\n\nOpen this link to choose a password and finish signing up for Kairso (works once, expires in %s):\n\n%s\n\nIf you didn't sign up, ignore this email."},
	},
}

func (s *service) canMail() bool { return s.mailer != nil && s.cfg.PublicURL != "" }

// link keeps the token in the URL fragment, which browsers don't send to servers or in Referer.
func (s *service) link(purpose, token string) string {
	page := "/set-password"
	if purpose == purposeVerify {
		page = "/verify-email"
	}
	return strings.TrimRight(s.cfg.PublicURL, "/") + page + "#token=" + token
}

// mail sends in the background, so response time doesn't reveal whether an account exists.
func (s *service) mail(purpose, to, name, locale, token string) {
	locale = i18n.Normalize(locale)
	ttl := i18n.T(locale, "%d giờ", int(tokenTTL[purpose].Hours()))
	if name == "" {
		name = to
	}
	t, ok := mailTexts[locale][purpose]
	if !ok {
		t = mailTexts[i18n.Default][purpose]
		t = mailText{i18n.T(locale, t.subject), i18n.T(locale, t.body)}
	}
	body := fmt.Sprintf(t.body, name, ttl, s.link(purpose, token))
	go func() {
		if err := s.mailer.Send(to, t.subject, body); err != nil {
			slog.Error("auth: cannot send email", "purpose", purpose, "error", err)
		}
	}()
}
