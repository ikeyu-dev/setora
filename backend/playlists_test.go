package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestPlaylistPersistence(t *testing.T) {
	dsn := os.Getenv("SETORA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SETORA_TEST_DATABASE_URL is unset")
	}
	db, err := openDatabase(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	owner := "test-" + rand.Text()
	defer db.Exec("DELETE FROM playlists WHERE owner_id=$1", owner)
	e := echo.New()
	s := newSessions(false)
	playlistAPI{db: db, sessions: s}.register(e)
	cookieFor := func(account string) *http.Cookie {
		res := httptest.NewRecorder()
		s.start(e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), res), profile{AccountID: account}, nil)
		return res.Result().Cookies()[0]
	}
	cookie := cookieFor(owner)
	request := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.Code, status, res.Body)
		}
		return res
	}

	res := request(http.MethodPost, "/api/playlists", `{"name":"ライブ"}`, cookie, http.StatusCreated)
	var created playlist
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := "/api/playlists/" + created.ID
	request(http.MethodGet, path, "", cookieFor(owner+"-other"), http.StatusNotFound)
	input := `{"name":"ライブ","revision":1,"tracks":[{"entry_id":"second","track_id":"0123456789012345678901","tags":["MC後","MC後"]},{"entry_id":"first","track_id":"0123456789012345678901","tags":["SEあり"]}]}`
	request(http.MethodPatch, path, input, cookie, http.StatusOK)
	request(http.MethodPatch, path, input, cookie, http.StatusConflict)
	res = request(http.MethodGet, path, "", cookie, http.StatusOK)
	var restored playlist
	if err := json.Unmarshal(res.Body.Bytes(), &restored); err != nil {
		t.Fatal(err)
	}
	if len(restored.Tracks) != 2 || restored.Tracks[0].EntryID != "second" ||
		len(restored.Tracks[0].Tags) != 1 || restored.Tracks[1].Tags[0] != "SEあり" {
		t.Fatalf("unexpected restored tracks: %#v", restored.Tracks)
	}
	request(http.MethodDelete, path, "", cookie, http.StatusNoContent)
	request(http.MethodGet, path, "", cookie, http.StatusNotFound)
}
