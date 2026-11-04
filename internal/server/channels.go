package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/store"
)

// channelRoutes adds the pages for alert channels.
func (s *Server) channelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /channels", s.requireUser(s.handleChannels))
	mux.HandleFunc("POST /channels", s.requireEditor(s.handleChannelCreate))
	mux.HandleFunc("POST /channels/{id}/test", s.requireEditor(s.handleChannelTest))
	mux.HandleFunc("POST /channels/{id}/delete", s.requireEditor(s.handleChannelDelete))
}

// channelsPage is what the channels template needs.
type channelsPage struct {
	Channels []store.Channel
	Kinds    []string
	Form     store.Channel // what was typed, when the form had an error
}

func (s *Server) handleChannels(w http.ResponseWriter, r *http.Request, user store.User) {
	s.showChannels(w, r, user, store.Channel{Kind: alert.KindEmail, Target: user.Email}, "")
}

// showChannels renders the channels page, with an error message if any.
func (s *Server) showChannels(w http.ResponseWriter, r *http.Request, user store.User, form store.Channel, formErr string) {
	channels, err := s.store.Channels(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	p := s.pageFor(r, user, "Alerts", channelsPage{Channels: channels, Kinds: alert.Kinds, Form: form})
	p.Error = formErr
	status := http.StatusOK
	if formErr != "" {
		status = http.StatusBadRequest
	}
	s.renderStatus(w, status, "channels", p)
}

func (s *Server) handleChannelCreate(w http.ResponseWriter, r *http.Request, user store.User) {
	c := store.Channel{
		OrgID:  user.OrgID,
		Name:   strings.TrimSpace(r.FormValue("name")),
		Kind:   r.FormValue("kind"),
		Target: strings.TrimSpace(r.FormValue("target")),
	}
	if msg := validChannel(c); msg != "" {
		s.showChannels(w, r, user, c, msg)
		return
	}
	if _, err := s.store.CreateChannel(r.Context(), c); err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, "/channels", "Alert channel added. Choose it on each monitor that should use it.")
}

// validChannel returns a message for the first problem in c, or "".
func validChannel(c store.Channel) string {
	switch {
	case c.Name == "":
		return "Please give the channel a name."
	case !slices.Contains(alert.Kinds, c.Kind):
		return "Please choose a channel type."
	case c.Kind == alert.KindEmail && !validEmail(c.Target):
		return "Please enter a valid email address."
	}
	if c.Kind != alert.KindEmail {
		u, err := url.Parse(c.Target)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "Please enter the webhook URL, starting with https://."
		}
	}
	return ""
}

func (s *Server) handleChannelTest(w http.ResponseWriter, r *http.Request, user store.User) {
	c, ok := s.loadChannel(w, r, user)
	if !ok {
		return
	}
	msg := alert.Message{
		Title: "Test alert from vigil",
		Text:  "If you can read this, the “" + c.Name + "” alert channel works.",
		Time:  time.Now(),
	}
	// Send while the user waits, so they see whether it worked.
	ctx, cancel := context.WithTimeout(r.Context(), sendTimeout)
	defer cancel()
	if err := s.sender.Send(ctx, c.Kind, c.Target, msg); err != nil {
		s.log.Warn("test alert failed", "channel", c.Name, "err", err)
		redirectNotice(w, r, "/channels", "The test alert to “"+c.Name+"” failed: "+err.Error())
		return
	}
	redirectNotice(w, r, "/channels", "Test alert sent to “"+c.Name+"”.")
}

func (s *Server) handleChannelDelete(w http.ResponseWriter, r *http.Request, user store.User) {
	c, ok := s.loadChannel(w, r, user)
	if !ok {
		return
	}
	if err := s.store.DeleteChannel(r.Context(), user.OrgID, c.ID); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/channels", "Alert channel deleted.")
}

// loadChannel loads the channel named in the URL, or shows an error page.
func (s *Server) loadChannel(w http.ResponseWriter, r *http.Request, user store.User) (store.Channel, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return store.Channel{}, false
	}
	c, err := s.store.Channel(r.Context(), user.OrgID, id)
	if err != nil {
		s.notFoundOr(w, user, err)
		return store.Channel{}, false
	}
	return c, true
}
