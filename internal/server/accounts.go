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
}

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
