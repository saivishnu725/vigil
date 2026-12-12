package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/auth"
	"github.com/saivishnu725/vigil/internal/store"
)

// inviteLife is how long an invitation link works.
const inviteLife = 7 * 24 * time.Hour

// teamRoutes adds the team page and invitation links.
func (s *Server) teamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /team", s.requireUser(s.handleTeam))
	mux.HandleFunc("POST /team/invite", s.requireOwner(s.handleTeamInvite))
	mux.HandleFunc("POST /team/{id}/role", s.requireOwner(s.handleTeamRole))
	mux.HandleFunc("POST /team/{id}/remove", s.requireOwner(s.handleTeamRemove))
	mux.HandleFunc("POST /team/invites/{id}/cancel", s.requireOwner(s.handleInviteCancel))
	mux.HandleFunc("GET /invite", s.handleInviteForm)
	mux.HandleFunc("POST /invite", s.handleInviteAccept)
}

// teamPage is what the team template needs.
type teamPage struct {
	Members []store.User
	Invites []store.Invite // sent but not accepted yet
}

func (s *Server) handleTeam(w http.ResponseWriter, r *http.Request, user store.User) {
	s.showTeam(w, r, user, "")
}

// showTeam renders the team page, with an error if any.
func (s *Server) showTeam(w http.ResponseWriter, r *http.Request, user store.User, formErr string) {
	members, err := s.store.TeamMembers(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	invites, err := s.store.PendingInvites(r.Context(), user.OrgID, time.Now())
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	p := s.pageFor(r, user, "Team", teamPage{Members: members, Invites: invites})
	p.Error = formErr
	status := http.StatusOK
	if formErr != "" {
		status = http.StatusBadRequest
	}
	s.renderStatus(w, status, "team", p)
}

// validInviteRole reports whether role may be given to someone invited.
// Only the person who signed up is an owner.
func validInviteRole(role string) bool {
	return role == store.RoleEditor || role == store.RoleViewer
}

func (s *Server) handleTeamInvite(w http.ResponseWriter, r *http.Request, user store.User) {
	email := strings.TrimSpace(r.FormValue("email"))
	role := r.FormValue("role")
	switch {
	case !validEmail(email):
		s.showTeam(w, r, user, "Please enter a valid email address.")
		return
	case !validInviteRole(role):
		s.showTeam(w, r, user, "Please choose view-only or edit access.")
		return
	}
	if _, err := s.store.UserByEmail(r.Context(), email); err == nil {
		s.showTeam(w, r, user, "That email address already has a vigil account. "+
			"An account belongs to one organisation, so please invite a different address.")
		return
	}

	token, err := s.store.CreateInvite(r.Context(), store.Invite{
		OrgID: user.OrgID, Email: email, Role: role, Expires: time.Now().Add(inviteLife),
	})
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	org, err := s.store.Org(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	access := "view"
	if role == store.RoleEditor {
		access = "view and change"
	}
	body := user.Email + " invited you to " + access + " the uptime monitors of " + org.Name + " on vigil.\n\n" +
		"Open this link within 7 days to set your password and join:\n" +
		s.baseURL + "/invite?token=" + token
	if err := s.sender.Mail.Send(r.Context(), email, "Join "+org.Name+" on vigil", body); err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, "/team", "Invitation sent to "+email+".")
}

func (s *Server) handleTeamRole(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	role := r.FormValue("role")
	switch {
	case !ok:
		s.renderError(w, http.StatusNotFound, user)
		return
	case id == user.ID:
		s.showTeam(w, r, user, "You cannot change your own access.")
		return
	case !validInviteRole(role):
		s.showTeam(w, r, user, "Please choose view-only or edit access.")
		return
	}
	if err := s.store.SetUserRole(r.Context(), user.OrgID, id, role); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/team", "Access changed.")
}

func (s *Server) handleTeamRemove(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	switch {
	case !ok:
		s.renderError(w, http.StatusNotFound, user)
		return
	case id == user.ID:
		s.showTeam(w, r, user, "You cannot remove yourself.")
		return
	}
	if err := s.store.RemoveUser(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/team", "Teammate removed.")
}

func (s *Server) handleInviteCancel(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.DeleteInvite(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/team", "Invitation cancelled. Its link no longer works.")
}

// Messages for invitation links that cannot be used.
const (
	inviteGoneText = "This invitation has expired, was cancelled, or was already used. " +
		"Ask the person who invited you to send a new one."
	inviteTakenText = "This email address already has a vigil account, and an account belongs to " +
		"one organisation only, so it cannot join a second one. Log in with that account instead, " +
		"or ask the person who invited you to invite a different email address."
)

// showInviteProblem explains why an invitation link cannot be used.
func (s *Server) showInviteProblem(w http.ResponseWriter, status int, title, text string) {
	s.renderStatus(w, status, "message", page{Title: title, Data: text})
}

// invitePage is what the invite template needs.
type invitePage struct {
	Token   string
	Email   string
	OrgName string
}

func (s *Server) handleInviteForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	inv, err := s.store.Invite(r.Context(), token, time.Now())
	if err != nil {
		s.showInviteProblem(w, http.StatusNotFound, "Invitation not found", inviteGoneText)
		return
	}
	// Say so now, rather than after the password has been typed.
	if _, err := s.store.UserByEmail(r.Context(), inv.Email); err == nil {
		s.showInviteProblem(w, http.StatusConflict, "You already have an account", inviteTakenText)
		return
	}
	org, err := s.store.Org(r.Context(), inv.OrgID)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	s.render(w, "invite", page{
		Title: "Join " + org.Name,
		Data:  invitePage{Token: token, Email: inv.Email, OrgName: org.Name},
	})
}

func (s *Server) handleInviteAccept(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	password := r.FormValue("password")
	if len(password) < auth.MinPasswordLength {
		inv, _ := s.store.Invite(r.Context(), token, time.Now())
		org, _ := s.store.Org(r.Context(), inv.OrgID)
		s.renderStatus(w, http.StatusBadRequest, "invite", page{
			Title: "Join " + org.Name,
			Error: "The password must be at least 8 characters.",
			Data:  invitePage{Token: token, Email: inv.Email, OrgName: org.Name},
		})
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	user, err := s.store.AcceptInvite(r.Context(), token, hash, time.Now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.showInviteProblem(w, http.StatusNotFound, "Invitation not found", inviteGoneText)
		return
	case errors.Is(err, store.ErrEmailTaken):
		s.showInviteProblem(w, http.StatusConflict, "You already have an account", inviteTakenText)
		return
	case err != nil:
		s.internalError(w, store.User{}, err)
		return
	}
	s.startSession(w, r, user)
}
