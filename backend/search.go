package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v5"
	"github.com/zmb3/spotify/v2"
)

type trackResult struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album"`
	DurationMS int      `json:"duration_ms"`
	ImageURL   string   `json:"image_url"`
	SpotifyURL string   `json:"spotify_url"`
}

func (s *sessions) searchTracks(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	entry, ok := s.lookup(c)
	if !ok || entry.spotify == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "ログインが必要です")
	}
	query := strings.TrimSpace(c.QueryParam("q"))
	if query == "" || utf8.RuneCountInString(query) > 200 {
		return echo.NewHTTPError(http.StatusBadRequest, "検索語は1〜200文字で入力してください")
	}
	offset, err := strconv.Atoi(c.QueryParamOr("offset", "0"))
	if err != nil || offset < 0 || offset > 1000 {
		return echo.NewHTTPError(http.StatusBadRequest, "offsetは0〜1000で指定してください")
	}

	ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
	defer cancel()
	result, err := entry.spotify.Search(ctx, query, spotify.SearchTypeTrack, spotify.Limit(10), spotify.Offset(offset))
	if err != nil {
		var upstream spotify.Error
		if errors.As(err, &upstream) && upstream.Status == http.StatusTooManyRequests {
			return echo.NewHTTPError(http.StatusTooManyRequests, "Spotifyの利用制限に達しました。時間をおいて再試行してください")
		}
		if errors.As(err, &upstream) && upstream.Status == http.StatusUnauthorized {
			return echo.NewHTTPError(http.StatusUnauthorized, "Spotifyに再ログインしてください")
		}
		return echo.NewHTTPError(http.StatusBadGateway, "Spotifyで楽曲を検索できませんでした")
	}

	tracks := make([]trackResult, 0)
	var nextOffset *int
	if result.Tracks != nil {
		for _, track := range result.Tracks.Tracks {
			if track.ID == "" {
				continue
			}
			tracks = append(tracks, describeTrack(&track))
		}
		if result.Tracks.Next != "" && offset+10 <= 1000 {
			next := offset + 10
			nextOffset = &next
		}
	}
	return c.JSON(http.StatusOK, struct {
		Tracks     []trackResult `json:"tracks"`
		NextOffset *int          `json:"next_offset"`
	}{tracks, nextOffset})
}

func describeTrack(track *spotify.FullTrack) trackResult {
	item := trackResult{ID: string(track.ID), Name: track.Name, Album: track.Album.Name, DurationMS: int(track.Duration), SpotifyURL: track.ExternalURLs["spotify"], Artists: make([]string, 0, len(track.Artists))}
	for _, artist := range track.Artists {
		item.Artists = append(item.Artists, artist.Name)
	}
	if len(track.Album.Images) > 0 {
		item.ImageURL = track.Album.Images[0].URL
	}
	return item
}

func (s *sessions) getTrack(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	entry, ok := s.lookup(c)
	if !ok || entry.spotify == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "ログインが必要です")
	}
	id := c.Param("id")
	if !spotifyTrackID.MatchString(id) {
		return echo.NewHTTPError(http.StatusBadRequest, "楽曲IDが不正です")
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
	defer cancel()
	track, err := entry.spotify.GetTrack(ctx, spotify.ID(id))
	if err != nil {
		var upstream spotify.Error
		if errors.As(err, &upstream) && upstream.Status == http.StatusNotFound {
			return echo.NewHTTPError(http.StatusNotFound, "楽曲が見つかりません")
		}
		if errors.As(err, &upstream) && upstream.Status == http.StatusTooManyRequests {
			return echo.NewHTTPError(http.StatusTooManyRequests, "Spotifyの利用制限に達しました")
		}
		return echo.NewHTTPError(http.StatusBadGateway, "Spotifyの楽曲情報を取得できませんでした")
	}
	return c.JSON(http.StatusOK, describeTrack(track))
}
