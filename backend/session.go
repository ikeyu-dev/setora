package main

import (
	"crypto/rand"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/zmb3/spotify/v2"
)

const sessionCookieName = "setora_session"
const sessionTTL = time.Hour

type profile struct {
	AccountID   string `json:"-"`
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type session struct {
	profile   profile
	spotify   *spotify.Client
	expiresAt time.Time
}

type sessions struct {
	mu      sync.Mutex
	entries map[string]session
	secure  bool
	csrf    *http.CrossOriginProtection
}

func newSessions(secure bool) *sessions {
	return &sessions{
		entries: make(map[string]session),
		secure:  secure,
		csrf:    http.NewCrossOriginProtection(),
	}
}

func (s *sessions) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *sessions) start(c *echo.Context, user profile, client *spotify.Client) {
	id := rand.Text()
	now := time.Now()
	previous, err := c.Cookie(sessionCookieName)

	s.mu.Lock()
	if err == nil {
		delete(s.entries, previous.Value)
	}
	for key, entry := range s.entries {
		if !now.Before(entry.expiresAt) {
			delete(s.entries, key)
		}
	}
	s.entries[id] = session{profile: user, spotify: client, expiresAt: now.Add(sessionTTL)}
	s.mu.Unlock()

	c.Response().Header().Set("Cache-Control", "no-store")
	c.SetCookie(s.cookie(id, int(sessionTTL/time.Second)))
}

func (s *sessions) lookup(c *echo.Context) (session, bool) {
	cookie, err := c.Cookie(sessionCookieName)
	if err != nil {
		return session{}, false
	}

	s.mu.Lock()
	entry, ok := s.entries[cookie.Value]
	if ok && !time.Now().Before(entry.expiresAt) {
		delete(s.entries, cookie.Value)
		ok = false
	}
	s.mu.Unlock()

	return entry, ok
}

func (s *sessions) me(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	entry, ok := s.lookup(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "ログインが必要です")
	}
	return c.JSON(http.StatusOK, entry.profile)
}

func (s *sessions) logout(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if err := s.csrf.Check(c.Request()); err != nil {
		return echo.NewHTTPError(http.StatusForbidden, "別オリジンからのログアウトは許可されていません")
	}
	if cookie, err := c.Cookie(sessionCookieName); err == nil {
		s.mu.Lock()
		delete(s.entries, cookie.Value)
		s.mu.Unlock()
	}
	c.SetCookie(s.cookie("", -1))
	return c.NoContent(http.StatusNoContent)
}
