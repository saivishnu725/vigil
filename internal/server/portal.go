package server

import (
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static
var staticFiles embed.FS

const (
	sessionCookie = "vigil_session"
	sessionLength = 30 * 24 * time.Hour
)

// page is what every portal template receives.
type page struct {
	Title  string
	User   store.User // zero when nobody is logged in
	Org    store.Org
	Error  string // shown in red at the top
	Notice string // shown in green at the top
	Data   any    // page-specific values
}

// templateFuncs are helpers that templates can call.
var templateFuncs = template.FuncMap{
	// when formats a time for display, or "never" for the zero time.
	"when": func(t time.Time) string {
		if t.IsZero() {
			return "never"
		}
		return t.Local().Format("2 Jan 2006 15:04")
	},
	// seconds and millis show a duration as a plain number for form fields.
	"seconds": func(d time.Duration) int64 { return int64(d / time.Second) },
	"millis":  func(d time.Duration) int64 { return d.Milliseconds() },
	// contains reports whether id is in ids, for ticking checkboxes.
	"contains": func(ids []int64, id int64) bool { return slices.Contains(ids, id) },
	// duration says how long an incident lasted (so far).
	"duration": func(i store.Incident) string { return i.Duration(time.Now()).String() },
	// ago says how long ago t was, roughly.
	"ago": func(t time.Time) string {
		if t.IsZero() {
			return "never"
		}
		return time.Since(t).Round(time.Minute).String() + " ago"
	},
}

// parseTemplates parses every page together with the shared layout.
func parseTemplates() (map[string]*template.Template, error) {
	names, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]*template.Template)
	for _, name := range names {
		if name == "templates/layout.html" {
			continue
		}
		t, err := template.New("").Funcs(templateFuncs).ParseFS(templateFiles, "templates/layout.html", name)
		if err != nil {
			return nil, err
		}
		pages[name[len("templates/"):len(name)-len(".html")]] = t
	}
	return pages, nil
}

// render shows a page with status 200.
func (s *Server) render(w http.ResponseWriter, name string, p page) {
	s.renderStatus(w, http.StatusOK, name, p)
}

// renderStatus shows a page with the given status code.
func (s *Server) renderStatus(w http.ResponseWriter, status int, name string, p page) {
	t, ok := s.templates[name]
	if !ok {
		s.log.Error("unknown template", "name", name)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "layout", p); err != nil {
		s.log.Error("render template", "name", name, "err", err)
	}
}

// renderError shows a short error page.
func (s *Server) renderError(w http.ResponseWriter, status int, user store.User) {
	s.renderStatus(w, status, "error", page{Title: http.StatusText(status), User: user})
}

// internalError logs err and shows a generic error page.
func (s *Server) internalError(w http.ResponseWriter, user store.User, err error) {
	s.log.Error("portal", "err", err)
	s.renderError(w, http.StatusInternalServerError, user)
}

// notFoundOr shows "not found" for store.ErrNotFound and an internal error
// for anything else.
func (s *Server) notFoundOr(w http.ResponseWriter, user store.User, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	s.internalError(w, user, err)
}

// pageFor fills in the parts of a page every logged-in view needs.
func (s *Server) pageFor(r *http.Request, user store.User, title string, data any) page {
	org, err := s.store.Org(r.Context(), user.OrgID)
	if err != nil {
		s.log.Error("load org", "err", err)
	}
	return page{
		Title:  title,
		User:   user,
		Org:    org,
		Notice: r.URL.Query().Get("notice"),
		Data:   data,
	}
}

// setSessionCookie logs the browser in with token.
func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,                 // not readable from JavaScript
		Secure:   s.secureCookies,      // only sent over HTTPS
		SameSite: http.SameSiteLaxMode, // not sent with cross-site form posts
	})
}

// clearSessionCookie logs the browser out.
func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// currentUser returns the logged-in user, if any.
func (s *Server) currentUser(r *http.Request) (store.User, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return store.User{}, false
	}
	user, err := s.store.UserBySession(r.Context(), cookie.Value, time.Now())
	if err != nil {
		return store.User{}, false
	}
	return user, true
}

// userHandler is a handler that knows who is logged in.
type userHandler func(w http.ResponseWriter, r *http.Request, user store.User)

// requireUser sends visitors who are not logged in to the login page.
func (s *Server) requireUser(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := s.currentUser(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r, user)
	}
}

// requireEditor only lets owners and editors through.
func (s *Server) requireEditor(next userHandler) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request, user store.User) {
		if !user.CanEdit() {
			s.renderError(w, http.StatusForbidden, user)
			return
		}
		next(w, r, user)
	})
}

// requireOwner only lets the org's owners through.
func (s *Server) requireOwner(next userHandler) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request, user store.User) {
		if user.Role != store.RoleOwner {
			s.renderError(w, http.StatusForbidden, user)
			return
		}
		next(w, r, user)
	})
}

// pathID reads a numeric {name} from the URL path.
func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil
}

// redirectNotice sends the browser to path with a message to show there.
func redirectNotice(w http.ResponseWriter, r *http.Request, path, notice string) {
	http.Redirect(w, r, path+"?notice="+template.URLQueryEscaper(notice), http.StatusSeeOther)
}
