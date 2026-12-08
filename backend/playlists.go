package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v5"
)

//go:embed playlists.sql
var playlistSchema string

type playlistEntry struct {
	EntryID string   `json:"entry_id"`
	TrackID string   `json:"track_id"`
	Tags    []string `json:"tags"`
}

type playlist struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Tracks      []playlistEntry `json:"tracks"`
	Revision    int64           `json:"revision"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type playlistAPI struct {
	db       *sql.DB
	sessions *sessions
	exports  *sync.Map
}

func openDatabase(dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, playlistSchema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (p playlistAPI) register(e *echo.Echo) {
	p.exports = &sync.Map{}
	e.POST("/api/playlists/:id/export/spotify", p.authorize(p.exportSpotify))
	e.GET("/api/playlists", p.authorize(p.list))
	e.POST("/api/playlists", p.authorize(p.create))
	e.GET("/api/playlists/:id", p.authorize(p.get))
	e.PATCH("/api/playlists/:id", p.authorize(p.update))
	e.DELETE("/api/playlists/:id", p.authorize(p.remove))
}

func (p playlistAPI) authorize(handler func(*echo.Context, string) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		entry, ok := p.sessions.lookup(c)
		if !ok {
			return echo.NewHTTPError(http.StatusUnauthorized, "ログインが必要です")
		}
		if err := p.sessions.csrf.Check(c.Request()); err != nil {
			return echo.NewHTTPError(http.StatusForbidden, "このオリジンからの操作は許可されていません")
		}
		if p.db == nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "プレイリストの保存先が設定されていません")
		}
		if entry.profile.AccountID == "" {
			return echo.NewHTTPError(http.StatusForbidden, "Spotifyアカウントを識別できません")
		}
		return handler(c, entry.profile.AccountID)
	}
}

const playlistColumns = "id, name, description, tracks, revision, created_at, updated_at"

func scanPlaylist(row interface{ Scan(...any) error }) (playlist, error) {
	var item playlist
	var tracks []byte
	err := row.Scan(&item.ID, &item.Name, &item.Description, &tracks, &item.Revision, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return item, err
	}
	return item, json.Unmarshal(tracks, &item.Tracks)
}

func playlistError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "プレイリストが見つかりません")
	}
	return echo.NewHTTPError(http.StatusInternalServerError, "プレイリストを処理できませんでした")
}

func (p playlistAPI) list(c *echo.Context, owner string) error {
	rows, err := p.db.QueryContext(c.Request().Context(), "SELECT "+playlistColumns+" FROM playlists WHERE owner_id=$1 ORDER BY updated_at DESC, id", owner)
	if err != nil {
		return playlistError(err)
	}
	defer rows.Close()
	items := []playlist{}
	for rows.Next() {
		item, err := scanPlaylist(rows)
		if err != nil {
			return playlistError(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return playlistError(err)
	}
	return c.JSON(http.StatusOK, items)
}

func (p playlistAPI) get(c *echo.Context, owner string) error {
	item, err := scanPlaylist(p.db.QueryRowContext(c.Request().Context(), "SELECT "+playlistColumns+" FROM playlists WHERE id=$1 AND owner_id=$2", c.Param("id"), owner))
	if err != nil {
		return playlistError(err)
	}
	return c.JSON(http.StatusOK, item)
}

type playlistInput struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Tracks      []playlistEntry `json:"tracks"`
	Revision    int64           `json:"revision"`
}

var spotifyTrackID = regexp.MustCompile("^[A-Za-z0-9]{22}$")
var playlistEntryID = regexp.MustCompile("^[A-Za-z0-9-]{1,64}$")

func readPlaylist(c *echo.Context) (playlistInput, error) {
	var input playlistInput
	dec := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20))
	if err := dec.Decode(&input); err != nil {
		return input, echo.NewHTTPError(http.StatusBadRequest, "プレイリストの形式が不正です")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 || utf8.RuneCountInString(input.Description) > 2000 || len(input.Tracks) > 200 {
		return input, echo.NewHTTPError(http.StatusBadRequest, "プレイリストの名前、説明、または曲数が範囲外です")
	}
	if input.Tracks == nil {
		input.Tracks = []playlistEntry{}
	}
	entries := make(map[string]bool)
	for i := range input.Tracks {
		entry := &input.Tracks[i]
		if !spotifyTrackID.MatchString(entry.TrackID) || !playlistEntryID.MatchString(entry.EntryID) || entries[entry.EntryID] || len(entry.Tags) > 20 {
			return input, echo.NewHTTPError(http.StatusBadRequest, "登録曲の形式が不正です")
		}
		entries[entry.EntryID] = true
		tags := make(map[string]bool)
		normalized := []string{}
		for _, tag := range entry.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || utf8.RuneCountInString(tag) > 50 {
				return input, echo.NewHTTPError(http.StatusBadRequest, "タグは1〜50文字で入力してください")
			}
			if !tags[tag] {
				tags[tag] = true
				normalized = append(normalized, tag)
			}
		}
		entry.Tags = normalized
	}
	return input, nil
}

func (p playlistAPI) create(c *echo.Context, owner string) error {
	input, err := readPlaylist(c)
	if err != nil {
		return err
	}
	tracks, err := json.Marshal(input.Tracks)
	if err != nil {
		return playlistError(err)
	}
	item, err := scanPlaylist(p.db.QueryRowContext(c.Request().Context(),
		"INSERT INTO playlists (id,owner_id,name,description,tracks) VALUES ($1,$2,$3,$4,$5) RETURNING "+playlistColumns,
		rand.Text(), owner, input.Name, input.Description, tracks))
	if err != nil {
		return playlistError(err)
	}
	return c.JSON(http.StatusCreated, item)
}

func (p playlistAPI) update(c *echo.Context, owner string) error {
	input, err := readPlaylist(c)
	if err != nil {
		return err
	}
	if input.Revision <= 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "保存時のrevisionを指定してください")
	}
	tracks, err := json.Marshal(input.Tracks)
	if err != nil {
		return playlistError(err)
	}
	ctx := c.Request().Context()
	id := c.Param("id")
	item, err := scanPlaylist(p.db.QueryRowContext(ctx,
		"UPDATE playlists SET name=$1,description=$2,tracks=$3,revision=revision+1,updated_at=now() WHERE id=$4 AND owner_id=$5 AND revision=$6 RETURNING "+playlistColumns,
		input.Name, input.Description, tracks, id, owner, input.Revision))
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if lookupErr := p.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM playlists WHERE id=$1 AND owner_id=$2)", id, owner).Scan(&exists); lookupErr != nil {
			return playlistError(lookupErr)
		}
		if exists {
			return echo.NewHTTPError(http.StatusConflict, "別の画面で更新されました。内容を確認してから再度保存してください")
		}
	}
	if err != nil {
		return playlistError(err)
	}
	return c.JSON(http.StatusOK, item)
}

func (p playlistAPI) remove(c *echo.Context, owner string) error {
	result, err := p.db.ExecContext(c.Request().Context(), "DELETE FROM playlists WHERE id=$1 AND owner_id=$2", c.Param("id"), owner)
	if err != nil {
		return playlistError(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return playlistError(err)
	}
	if n == 0 {
		return playlistError(sql.ErrNoRows)
	}
	return c.NoContent(http.StatusNoContent)
}
