package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf(".env の読み込みに失敗しました: %v", err)
	}
	if os.Getenv("SPOTIFY_ID") == "" || os.Getenv("SPOTIFY_SECRET") == "" {
		log.Fatal("SPOTIFY_IDとSPOTIFY_SECRETを設定してください")
	}
	if os.Getenv("REDIRECT_URI") == "" {
		log.Fatal("REDIRECT_URIが設定されていません")
	}

	redirectURI := os.Getenv("REDIRECT_URI")

	scopes := []string{spotifyauth.ScopeUserReadPrivate, spotifyauth.ScopePlaylistModifyPrivate}
	playbackEnabled := os.Getenv("SPOTIFY_PLAYBACK_ENABLED") == "true"
	if playbackEnabled {
		scopes = append(scopes, spotifyauth.ScopeStreaming, spotifyauth.ScopeUserModifyPlaybackState)
	}
	auth := spotifyauth.New(
		spotifyauth.WithRedirectURL(redirectURI),
		spotifyauth.WithScopes(scopes...),
	)

	spotifyHTTP := &http.Client{Timeout: 10 * time.Second}
	spotifyContext := context.WithValue(context.Background(), oauth2.HTTPClient, spotifyHTTP)

	e := echo.New()
	origins := []string{"http://127.0.0.1:8181"}
	frontendOrigin := os.Getenv("FRONTEND_ORIGIN")
	destination := "/api/me"
	if frontendOrigin != "" {
		origin, err := url.Parse(frontendOrigin)
		if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
			log.Fatal("FRONTEND_ORIGINにはスキーム、ホスト、ポートだけを指定してください")
		}
		origins = append(origins, frontendOrigin)
		destination = frontendOrigin + "/"
	}
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     origins,
		AllowCredentials: true,
	}))
	e.Use(middleware.Recover())
	sessions := newSessions(strings.HasPrefix(redirectURI, "https://"))
	if frontendOrigin != "" {
		if err := sessions.csrf.AddTrustedOrigin(frontendOrigin); err != nil {
			log.Fatal("FRONTEND_ORIGINをログアウトの許可先に設定できません")
		}
	}

	var db *sql.DB
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		var err error
		db, err = openDatabase(databaseURL)
		if err != nil {
			log.Fatal("PostgreSQLの初期化に失敗しました")
		}
		defer db.Close()
	}
	playlists := playlistAPI{db: db, sessions: sessions}
	playlists.register(e)
	if playbackEnabled {
		e.GET("/api/spotify/playback-token", sessions.playbackToken)
		e.POST("/api/playlists/:id/play", playlists.authorize(playlists.play))
	}
	e.GET("/api/me", sessions.me)
	e.GET("/api/spotify/search", sessions.searchTracks)
	e.GET("/api/spotify/tracks/:id", sessions.getTrack)
	e.POST("/auth/logout", sessions.logout)

	e.GET("/health", health)

	e.GET("/auth/login", func(c *echo.Context) error {
		bytes := make([]byte, 32)
		if _, err := rand.Read(bytes); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "stateの生成に失敗しました")
		}
		state := hex.EncodeToString(bytes)
		c.SetCookie(&http.Cookie{
			Name:     "spotify_oauth_state",
			Value:    state,
			Path:     "/auth/spotify/callback",
			MaxAge:   300,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   sessions.secure,
		})
		return c.Redirect(http.StatusFound, auth.AuthURL(state))
	})
	authFailure := func(c *echo.Context, status int, code, message string) error {
		if frontendOrigin == "" {
			return echo.NewHTTPError(status, message)
		}
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.Redirect(http.StatusSeeOther, frontendOrigin+"/?auth_error="+url.QueryEscape(code))
	}

	e.GET("/auth/spotify/callback", func(c *echo.Context) error {
		stateCookie, err := c.Cookie("spotify_oauth_state")
		if err != nil || stateCookie.Value == "" {
			return authFailure(c, http.StatusBadRequest, "expired", "ログインの有効時間が切れました。最初からやり直してください")
		}
		c.SetCookie(&http.Cookie{
			Name:     "spotify_oauth_state",
			Path:     "/auth/spotify/callback",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   sessions.secure,
		})

		token, err := auth.Token(context.WithValue(c.Request().Context(), oauth2.HTTPClient, spotifyHTTP), stateCookie.Value, c.Request())
		if err != nil {
			if c.QueryParam("error") == "access_denied" {
				return authFailure(c, http.StatusUnauthorized, "denied", "Spotifyの認可がキャンセルされました")
			}
			return authFailure(c, http.StatusUnauthorized, "failed", "Spotifyの認証に失敗しました")
		}
		httpClient := auth.Client(spotifyContext, token)
		req, err := http.NewRequestWithContext(c.Request().Context(), http.MethodGet, "https://api.spotify.com/v1/me", nil)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "プロフィール取得を開始できませんでした")
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return authFailure(c, http.StatusBadGateway, "profile", "Spotifyのプロフィールを取得できませんでした")
		}
		defer res.Body.Close()
		var user struct {
			ID          string `json:"id"`
			AccountID   string `json:"account_id"`
			DisplayName string `json:"display_name"`
		}
		if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&user) != nil || user.ID == "" {
			return authFailure(c, http.StatusBadGateway, "profile", "Spotifyのプロフィールを取得できませんでした")
		}
		sessions.start(c, profile{ID: user.ID, AccountID: user.AccountID, DisplayName: user.DisplayName}, spotify.New(httpClient))
		return c.Redirect(http.StatusSeeOther, destination)
	})

	if err := e.Start("0.0.0.0:8180"); err != nil {
		log.Fatal(err)
	}
}
