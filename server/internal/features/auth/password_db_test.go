package auth_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/features/admin"
	"github.com/alexcao194/kairso/internal/features/auth"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/jwt"
)

// fakeFirebase treats the ID token as a key into a map of verified tokens.
type fakeFirebase map[string]*auth.FirebaseToken

func (f fakeFirebase) VerifyIDToken(_ context.Context, t string) (*auth.FirebaseToken, error) {
	return f[t], nil
}

type fakeMail chan string

func (f fakeMail) Send(_, _, body string) error { f <- body; return nil }

var tokenRe = regexp.MustCompile(`#token=(\S+)`)

func (f fakeMail) token(t *testing.T) string {
	t.Helper()
	select {
	case body := <-f:
		return tokenRe.FindStringSubmatch(body)[1]
	case <-time.After(3 * time.Second):
		t.Fatal("no email")
		return ""
	}
}

func forbidden(err error) bool { _, ok := httpx.AsForbidden(err); return ok }

// Runs against a real migrated database (see workspace/sample_db_test.go).
func TestPasswordSignIn(t *testing.T) {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	sfx := time.Now().Format("150405.000000")
	mail := func(name string) string { return name + sfx + "@acme.vn" }
	cfg := &config.AppConfig{JWTSecret: "s", AccessTokenDuration: time.Minute, RefreshTokenDuration: time.Hour, PublicURL: "https://k.test"}
	fb := fakeFirebase{
		"old":      {UID: "old" + sfx, Email: mail("old"), SignInProvider: "password"},
		"google":   {UID: "g" + sfx, Email: mail("google"), EmailVerified: true, SignInProvider: "google.com", Name: "G"},
		"victim":   {UID: "v" + sfx, Email: mail("victim"), EmailVerified: true, SignInProvider: "google.com"},
		"attacker": {UID: "a" + sfx, Email: mail("member"), EmailVerified: false, SignInProvider: "password"},
	}
	jwtSvc := jwt.NewJWTService("s")
	svc := auth.NewService(auth.NewRepository(pool), fb, jwtSvc, cfg)
	adm := admin.NewService(admin.NewRepository(pool), cfg, nil, false)
	svc.SetPolicy(adm)
	adm.SetAccounts(svc)

	// First account: needs the setup code and becomes admin.
	exec(`UPDATE users SET is_instance_admin = false`)
	if m, err := svc.Methods(ctx); err != nil || !m.SetupRequired {
		t.Fatalf("methods = %+v, %v", m, err)
	}
	if _, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("root"), Password: "longenough"}, "vi"); !errors.Is(err, auth.ErrSetupCode) {
		t.Fatalf("register without the code: %v", err)
	}
	root, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("root"), Password: "longenough", SetupCode: svc.SetupCodeForTest()}, "vi")
	must(err)
	if !adm.IsAdmin(ctx, root.User.ID) {
		t.Error("first account is not admin")
	}

	// Later accounts are ordinary, case-insensitive on email, and duplicates are refused.
	member, err := svc.Register(ctx, auth.SignUpRequest{Email: " " + mail("Member"), Password: "longenough"}, "vi")
	must(err)
	if adm.IsAdmin(ctx, member.User.ID) {
		t.Error("second account is admin")
	}
	if _, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("member"), Password: "longenough"}, "vi"); !errors.Is(err, auth.ErrEmailTaken) {
		t.Errorf("duplicate email: %v", err)
	}
	if _, err := svc.Login(ctx, auth.PasswordLoginRequest{Email: mail("MEMBER"), Password: "longenough"}); err != nil {
		t.Errorf("login: %v", err)
	}
	for _, r := range []auth.PasswordLoginRequest{{Email: mail("member"), Password: "wrong-pass"}, {Email: mail("nobody"), Password: "longenough"}} {
		if _, err := svc.Login(ctx, r); !errors.Is(err, auth.ErrBadCredentials) {
			t.Errorf("bad login: %v", err)
		}
	}
	// An unverified Firebase identity can't get into an existing account.
	if _, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "attacker"}); !forbidden(err) {
		t.Errorf("unverified takeover: %v", err)
	}

	// Firebase email account: old apps still get a session, new ones must choose a new password.
	oldApp, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "old"})
	must(err)
	if oldApp.AccessToken == "" {
		t.Error("old app got no session")
	}
	setup, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "old", PasswordSetup: true})
	must(err)
	if setup.AccessToken != "" || setup.RefreshToken != "" || setup.PasswordToken == "" {
		t.Fatalf("setup answer = %+v", setup)
	}
	time.Sleep(1100 * time.Millisecond) // JWT times are whole seconds
	if _, err := svc.SetPassword(ctx, setup.PasswordToken, "short"); err == nil {
		t.Error("short password accepted")
	}
	done, err := svc.SetPassword(ctx, setup.PasswordToken, "brand new one")
	must(err)
	if done.User.ID != oldApp.User.ID || done.AccessToken == "" {
		t.Error("setup did not sign in to the same account")
	}
	if _, err := svc.SetPassword(ctx, setup.PasswordToken, "another one!"); !errors.Is(err, auth.ErrInvalidLink) {
		t.Errorf("token used twice: %v", err)
	}
	if _, err := svc.Refresh(ctx, oldApp.RefreshToken); err == nil {
		t.Error("session from before the password change still refreshes")
	}
	if _, err := svc.Refresh(ctx, done.RefreshToken); err != nil {
		t.Errorf("new session: %v", err)
	}
	if _, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "old"}); !forbidden(err) {
		t.Errorf("old Firebase password still works: %v", err)
	}

	// Google keeps working and never has to set a password, even after adding one.
	for i := range 2 {
		g, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "google", PasswordSetup: true})
		must(err)
		if g.AccessToken == "" {
			t.Fatalf("google sign-in %d: %+v", i, g)
		}
		if i == 0 {
			_, err = svc.ChangePassword(ctx, g.User.ID, "", "google password")
			must(err)
			if _, err := svc.ChangePassword(ctx, g.User.ID, "", "something else"); !errors.Is(err, auth.ErrWrongPassword) {
				t.Errorf("change without the current password: %v", err)
			}
		}
	}

	// Someone registers victim's address first; the proven owner takes the account over.
	squat, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("victim"), Password: "squatter pw"}, "vi")
	must(err)
	time.Sleep(1100 * time.Millisecond)
	owner, err := svc.LoginWithFirebase(ctx, auth.FirebaseLoginRequest{IDToken: "victim", PasswordSetup: true})
	must(err)
	if owner.User.ID != squat.User.ID || !owner.User.EmailVerified {
		t.Error("google sign-in was not linked")
	}
	if _, err := svc.Login(ctx, auth.PasswordLoginRequest{Email: mail("victim"), Password: "squatter pw"}); !errors.Is(err, auth.ErrBadCredentials) {
		t.Errorf("squatter still signs in: %v", err)
	}
	if _, err := svc.Refresh(ctx, squat.RefreshToken); err == nil {
		t.Error("squatter's session still refreshes")
	}

	// Admin creates an account, hands out the link, then edits the profile.
	rootID := root.User.ID
	link, err := adm.CreateUser(ctx, rootID, admin.AdminCreateUserRequest{Name: "Hoa", Email: mail("hoa")})
	must(err)
	hoa, err := svc.SetPassword(ctx, link.Token, "hoa password")
	must(err)
	if hoa.User.ID != link.UserID || hoa.User.EmailVerified {
		t.Errorf("admin link must not verify the email: %+v", hoa.User)
	}
	stale, err := adm.PasswordLink(ctx, rootID, link.UserID)
	must(err)
	str := func(s string) *string { return &s }
	upd, err := adm.UpdateUser(ctx, rootID, link.UserID, admin.AdminUpdateUserRequest{Name: str("Hoa Trần"), Email: str(mail("hoa2"))})
	must(err)
	if upd.Name != "Hoa Trần" || upd.Email != mail("hoa2") || !upd.HasPassword {
		t.Errorf("updated user = %+v", upd)
	}
	if _, err := svc.SetPassword(ctx, stale.Token, "whatever pw"); !errors.Is(err, auth.ErrInvalidLink) {
		t.Errorf("link from before the email change: %v", err)
	}
	if _, err := adm.UpdateUser(ctx, rootID, link.UserID, admin.AdminUpdateUserRequest{Email: str(mail("member"))}); !errors.Is(err, admin.ErrEmailTaken) {
		t.Errorf("taken email: %v", err)
	}
	must(adm.DeleteUser(ctx, rootID, link.UserID))
	if _, err := svc.Login(ctx, auth.PasswordLoginRequest{Email: mail("hoa2"), Password: "hoa password"}); !errors.Is(err, auth.ErrBadCredentials) {
		t.Errorf("deleted user signs in: %v", err)
	}

	// With email: forgot password, and an allow list that only trusts verified addresses.
	box := make(fakeMail, 4)
	svc.SetMailer(box)
	must(svc.Forgot(ctx, mail("nobody")))
	must(svc.Forgot(ctx, mail("member")))
	reset, err := svc.SetPassword(ctx, box.token(t), "member again")
	must(err)
	if !reset.User.EmailVerified {
		t.Error("a link from the mailbox should verify the email")
	}
	exec(`UPDATE instance_settings SET signup_mode = 'restricted', allowed_emails = ARRAY[$1]`, mail("invited"))
	t.Cleanup(func() { exec(`UPDATE instance_settings SET signup_mode = 'open', allowed_emails = '{}'`) })
	if _, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("stranger"), Password: "longenough"}, "vi"); !forbidden(err) {
		t.Errorf("not on the allow list: %v", err)
	}
	pending, err := svc.Register(ctx, auth.SignUpRequest{Email: mail("invited"), Password: "longenough"}, "vi")
	must(err)
	if !pending.EmailSent || pending.AccessToken != "" {
		t.Fatalf("restricted sign-up = %+v", pending)
	}
	joined, err := svc.SetPassword(ctx, box.token(t), "invited password")
	must(err)
	if !joined.User.EmailVerified {
		t.Error("invited user is not verified")
	}

	// Guessing is cut off.
	for range 10 {
		_, err = svc.Login(ctx, auth.PasswordLoginRequest{Email: mail("invited"), Password: "guess guess"})
	}
	if _, err = svc.Login(ctx, auth.PasswordLoginRequest{Email: mail("invited"), Password: "guess guess"}); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Errorf("no rate limit: %v", err)
	}
}
