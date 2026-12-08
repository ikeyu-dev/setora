package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/zmb3/spotify/v2"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSpotifySearchUsesDevelopmentModeLimit(t *testing.T) {
	upstream := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		query := req.URL.Query()
		if req.URL.Path != "/v1/search" || query.Get("q") != "song artist" || query.Get("type") != "track" || query.Get("limit") != "10" || query.Get("offset") != "10" {
			t.Fatalf("unexpected Spotify request: %s", req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"tracks":{"next":"https://api.spotify.com/v1/search?offset=20","items":[{"id":"test","name":"Test Song","duration_ms":123000,"artists":[{"name":"Artist"}],"album":{"name":"Album"}}]}}`)),
		}, nil
	})}
	e := echo.New()
	store := newSessions(false)
	e.GET("/api/spotify/search", store.searchTracks)
	issued := httptest.NewRecorder()
	store.start(e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), issued), profile{ID: "user"}, spotify.New(upstream))

	req := httptest.NewRequest(http.MethodGet, "/api/spotify/search?q=song+artist&offset=10", nil)
	req.AddCookie(issued.Result().Cookies()[0])
	res := httptest.NewRecorder()
	e.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"next_offset":20`) || !strings.Contains(res.Body.String(), `"artists":["Artist"]`) {
		t.Fatalf("unexpected API response: %d %s", res.Code, res.Body.String())
	}
}
