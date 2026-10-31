package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/auth"
	"github.com/saivishnu725/vigil/internal/store"
)

// accountRoutes adds sign-up, log-in and log-out.
func (s *Server) accountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /signup", s.handleSignupForm)
	mux.HandleFunc("POST /signup", s.handleSignup)
	mux.HandleFunc("GET /login", s.handleLoginForm)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /forgot", s.handleForgotForm)
	mux.HandleFunc("POST /forgot", s.handleForgot)
	mux.HandleFunc("GET /reset", s.handleResetForm)
	mux.HandleFunc("POST /reset", s.handleReset)
}

// resetLinkLife is how long a password reset link works.
const resetLinkLife = time.Hour

// signupForm holds what was typed into the sign-up form.
type signupForm struct {
	Org   string
	Email string
}

func (s *Server) handleSignupForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, "signup", page{Title: "Sign up", Data: signupForm{}})
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	form := signupForm{
		Org:   strings.TrimSpace(r.FormValue("org")),
		Email: strings.TrimSpace(r.FormValue("email")),
	}
	password := r.FormValue("password")

	// showError shows the form again, keeping what was typed.
	showError := func(msg string) {
		s.renderStatus(w, http.StatusBadRequest, "signup", page{Title: "Sign up", Error: msg, Data: form})
	}
	switch {
	case form.Org == "":
		showError("Please enter an organisation name.")
		return
	case !validEmail(form.Email):
		showError("Please enter a valid email address.")
		return
	case len(password) < auth.MinPasswordLength:
		showError("The password must be at least 8 characters.")
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	user, err := s.store.SignUp(r.Context(), form.Org, form.Email, hash)
	if errors.Is(err, store.ErrEmailTaken) {
		showError("That email address already has an account.")
		return
	}
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	s.startSession(w, r, user)
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, "login", page{Title: "Log in", Notice: r.URL.Query().Get("notice"), Data: signupForm{}})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")

	user, err := s.store.UserByEmail(r.Context(), email)
	if err == nil {
		err = auth.CheckPassword(user.PasswordHash, password)
	}
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && !errors.Is(err, auth.ErrWrongPassword) {
			s.log.Error("log in", "err", err)
		}
		// The same message either way, so nobody can test which emails exist.
		s.renderStatus(w, http.StatusUnauthorized, "login", page{
			Title: "Log in",
			Error: "Wrong email or password.",
			Data:  signupForm{Email: email},
		})
		return
	}
	s.startSession(w, r, user)
}

// startSession logs the user in and goes to the dashboard.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user store.User) {
	expires := time.Now().Add(sessionLength)
	token, err := s.store.CreateSession(r.Context(), user.ID, expires)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	s.setSessionCookie(w, token, expires)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := s.store.DeleteSession(r.Context(), cookie.Value); err != nil {
			s.log.Error("log out", "err", err)
		}
	}
	s.clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// validEmail does a light sanity check; the real test is whether mail arrives.
func validEmail(email string) bool {
	at := strings.Index(email, "@")
	return at > 0 && at < len(email)-1 && !strings.ContainsAny(email, " \r\n")
}

func (s *Server) handleForgotForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, "forgot", page{Title: "Reset password"})
}

func (s *Server) handleForgot(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	// Say the same thing whether or not the account exists.
	const notice = "If that email has an account, a reset link is on its way."

	user, err := s.store.UserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		redirectNotice(w, r, "/login", notice)
		return
	}
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}

	token, err := s.store.CreatePasswordReset(r.Context(), user.ID, time.Now().Add(resetLinkLife))
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	link := s.baseURL + "/reset?token=" + token
	body := "Someone asked to reset the password of your vigil account.\n\n" +
		"Open this link within an hour to choose a new password:\n" + link + "\n\n" +
		"If it was not you, ignore this email."
	if err := s.sender.Mail.Send(r.Context(), user.Email, "Reset your vigil password", body); err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	redirectNotice(w, r, "/login", notice)
}

// resetForm holds the token of the reset link.
type resetForm struct {
	Token string
}

func (s *Server) handleResetForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, "reset", page{Title: "New password", Data: resetForm{Token: r.URL.Query().Get("token")}})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	form := resetForm{Token: r.FormValue("token")}
	password := r.FormValue("password")
	if len(password) < auth.MinPasswordLength {
		s.renderStatus(w, http.StatusBadRequest, "reset", page{
			Title: "New password", Error: "The password must be at least 8 characters.", Data: form,
		})
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	err = s.store.UsePasswordReset(r.Context(), form.Token, hash, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		s.renderStatus(w, http.StatusBadRequest, "reset", page{
			Title: "New password", Error: "This link has expired or was already used. Ask for a new one.", Data: form,
		})
		return
	}
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	redirectNotice(w, r, "/login", "Password changed. Log in with your new password.")
}
