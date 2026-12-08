package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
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

	auth := spotifyauth.New(
		spotifyauth.WithRedirectURL(redirectURI),
		spotifyauth.WithScopes(spotifyauth.ScopeUserReadPrivate),
	)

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

	e.GET("/api/me", sessions.me)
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
	e.GET("/auth/spotify/callback", func(c *echo.Context) error {
		stateCookie, err := c.Cookie("spotify_oauth_state")
		if err != nil || stateCookie.Value == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "state cookieがありません")
		}
		c.SetCookie(&http.Cookie{
			Name:     "spotify_oauth_state",
			Path:     "/auth/spotify/callback",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   sessions.secure,
		})

		token, err := auth.Token(c.Request().Context(), stateCookie.Value, c.Request())
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyの認証に失敗しました")
		}
		client := spotify.New(auth.Client(c.Request().Context(), token))
		user, err := client.CurrentUser(c.Request().Context())
		if err != nil {
			return echo.NewHTTPError(http.StatusBadGateway, "Spotifyのプロフィールを取得できませんでした")
		}
		sessions.start(c, profile{ID: user.ID, DisplayName: user.DisplayName})
		return c.Redirect(http.StatusSeeOther, destination)
	})

	if err := e.Start("0.0.0.0:8180"); err != nil {
		log.Fatal(err)
	}
}
