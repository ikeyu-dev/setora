package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/labstack/echo/v5"
)

type exportResult struct {
	URL   string `json:"spotify_url"`
	Added int    `json:"added"`
	Total int    `json:"total"`
}

func (p playlistAPI) exportSpotify(c *echo.Context, owner string) error {
	entry, ok := p.sessions.lookup(c)
	if !ok || entry.spotify == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyにログインしてください")
	}
	id := c.Param("id")
	key := [2]string{owner, id}
	if _, busy := p.exports.LoadOrStore(key, struct{}{}); busy {
		return echo.NewHTTPError(http.StatusConflict, "このセトリはエクスポート中です")
	}
	defer p.exports.Delete(key)

	ctx, cancel := context.WithTimeout(c.Request().Context(), 45*time.Second)
	defer cancel()
	item, err := scanPlaylist(p.db.QueryRowContext(ctx, "SELECT "+playlistColumns+" FROM playlists WHERE id=$1 AND owner_id=$2", id, owner))
	if err != nil {
		return playlistError(err)
	}
	if len(item.Tracks) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "エクスポートする曲を追加してください")
	}
	token, err := entry.spotify.Token()
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyに再ログインしてください")
	}

	var created struct {
		ID    string            `json:"id"`
		Links map[string]string `json:"external_urls"`
	}
	status, err := postSpotify(ctx, token.AccessToken, "/me/playlists", map[string]any{
		"name": item.Name, "description": item.Description, "public": false,
	}, &created)
	if err != nil || created.ID == "" {
		switch status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyに再ログインしてプレイリスト作成を許可してください")
		case http.StatusTooManyRequests:
			return echo.NewHTTPError(status, "Spotifyの利用制限に達しました")
		default:
			return echo.NewHTTPError(http.StatusBadGateway, "Spotifyプレイリストの作成結果を確認できませんでした。Spotify側の一覧を確認してください")
		}
	}

	result := exportResult{URL: created.Links["spotify"], Total: len(item.Tracks)}
	if result.URL == "" {
		result.URL = "https://open.spotify.com/playlist/" + url.PathEscape(created.ID)
	}
	for start := 0; start < len(item.Tracks); start += 100 {
		tracks := item.Tracks[start:min(start+100, len(item.Tracks))]
		uris := make([]string, 0, len(tracks))
		for _, track := range tracks {
			uris = append(uris, "spotify:track:"+track.TrackID)
		}
		status, err := postSpotify(ctx, token.AccessToken, "/playlists/"+url.PathEscape(created.ID)+"/items", map[string][]string{"uris": uris}, nil)
		if err != nil {
			if status != http.StatusTooManyRequests {
				status = http.StatusBadGateway
			}
			return c.JSON(status, result)
		}
		result.Added += len(tracks)
	}
	return c.JSON(http.StatusCreated, result)
}

func postSpotify(ctx context.Context, token, path string, body any, result any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.spotify.com/v1"+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return res.StatusCode, echo.NewHTTPError(res.StatusCode, "Spotify APIエラー")
	}
	if result != nil {
		return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(result)
	}
	_, err = io.Copy(io.Discard, res.Body)
	return res.StatusCode, err
}
