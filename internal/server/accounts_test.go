package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// browser is a tiny test client that keeps the session cookie.
type browser struct {
	t       *testing.T
	h       http.Handler
	cookies []*http.Cookie
}

// post submits a form and returns the response.
func (b *browser) post(path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.do(req)
}

// get fetches a page and returns the response.
func (b *browser) get(path string) *httptest.ResponseRecorder {
	return b.do(httptest.NewRequest("GET", path, nil))
}

func (b *browser) do(req *http.Request) *httptest.ResponseRecorder {
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			b.cookies = nil
		} else {
			b.cookies = []*http.Cookie{c}
		}
	}
	return rec
}

// signUp creates an account and leaves the browser logged in.
func signUp(t *testing.T, srv *Server, email string) *browser {
	t.Helper()
	b := &browser{t: t, h: srv.Handler()}
	rec := b.post("/signup", url.Values{"org": {"Acme"}, "email": {email}, "password": {"password123"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign up: status %d, body:\n%s", rec.Code, rec.Body)
	}
	return b
}

func TestSignupLoginLogout(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	if rec := b.get("/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Acme") {
		t.Fatalf("dashboard after sign up: status %d", rec.Code)
	}

	b.post("/logout", nil)
	if rec := b.get("/"); rec.Code != http.StatusSeeOther {
		t.Errorf("dashboard after log out: status %d, want a redirect to /login", rec.Code)
	}

	if rec := b.post("/login", url.Values{"email": {"me@example.com"}, "password": {"wrong-password"}}); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong password: status %d, want 401", rec.Code)
	}
	if rec := b.post("/login", url.Values{"email": {"me@example.com"}, "password": {"password123"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("right password: status %d, want a redirect", rec.Code)
	}
	if rec := b.get("/"); rec.Code != http.StatusOK {
		t.Errorf("dashboard after log in: status %d", rec.Code)
	}

	// The same email cannot sign up twice.
	other := &browser{t: t, h: srv.Handler()}
	rec := other.post("/signup", url.Values{"org": {"X"}, "email": {"ME@example.com"}, "password": {"password123"}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("duplicate sign up: status %d, want 400", rec.Code)
	}
}

func TestCrossSiteFormPostIsRefused(t *testing.T) {
	srv, _ := newTestServer(t)
	req := httptest.NewRequest("POST", "/login", strings.NewReader("email=a@b.c&password=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status %d, want 403", rec.Code)
	}
}

// fakeMailer remembers the last email instead of sending it.
type fakeMailer struct {
	to, subject, body string
}

func (m *fakeMailer) Send(ctx context.Context, to, subject, body string) error {
	m.to, m.subject, m.body = to, subject, body
	return nil
}

func TestPasswordReset(t *testing.T) {
	srv, _ := newTestServer(t)
	mailer := &fakeMailer{}
	srv.sender.Mail = mailer
	signUp(t, srv, "me@example.com")

	b := &browser{t: t, h: srv.Handler()}
	b.post("/forgot", url.Values{"email": {"me@example.com"}})
	_, link, ok := strings.Cut(mailer.body, "/reset?token=")
	if !ok {
		t.Fatalf("no reset link in the email: %q", mailer.body)
	}
	token := strings.Fields(link)[0]

	if rec := b.post("/reset", url.Values{"token": {token}, "password": {"brand-new-pass"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("reset: status %d", rec.Code)
	}
	if rec := b.post("/login", url.Values{"email": {"me@example.com"}, "password": {"brand-new-pass"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("log in with new password: status %d", rec.Code)
	}
	if rec := b.post("/reset", url.Values{"token": {token}, "password": {"another-pass"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("reused link: status %d, want 400", rec.Code)
	}
}

// itoa formats an ID for a URL path.
func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
