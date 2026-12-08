package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/zmb3/spotify/v2"
)

func (s *sessions) playbackToken(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	entry, ok := s.lookup(c)
	if !ok || entry.spotify == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyにログインしてください")
	}
	token, err := entry.spotify.Token()
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyに再ログインしてください")
	}
	return c.JSON(http.StatusOK, map[string]string{"access_token": token.AccessToken})
}

func (p playlistAPI) play(c *echo.Context, owner string) error {
	entry, ok := p.sessions.lookup(c)
	if !ok || entry.spotify == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyにログインしてください")
	}
	var input struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 4096)).Decode(&input); err != nil || input.DeviceID == "" || len(input.DeviceID) > 200 {
		return echo.NewHTTPError(http.StatusBadRequest, "Spotifyの再生デバイスを指定してください")
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
	defer cancel()
	item, err := scanPlaylist(p.db.QueryRowContext(ctx, "SELECT "+playlistColumns+" FROM playlists WHERE id=$1 AND owner_id=$2", c.Param("id"), owner))
	if err != nil {
		return playlistError(err)
	}
	if len(item.Tracks) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "再生する曲を追加してください")
	}
	uris := make([]spotify.URI, 0, len(item.Tracks))
	for _, track := range item.Tracks {
		uris = append(uris, spotify.URI("spotify:track:"+track.TrackID))
	}
	device := spotify.ID(input.DeviceID)
	if err := entry.spotify.PlayOpt(ctx, &spotify.PlayOptions{DeviceID: &device, URIs: uris}); err != nil {
		var upstream spotify.Error
		if errors.As(err, &upstream) && upstream.Status == http.StatusTooManyRequests {
			return echo.NewHTTPError(http.StatusTooManyRequests, "Spotifyの利用制限に達しました")
		}
		return echo.NewHTTPError(http.StatusBadGateway, "Spotifyで再生を開始できませんでした。アカウントとデバイスを確認してください")
	}
	return c.NoContent(http.StatusNoContent)
}
