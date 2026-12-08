package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestSessionLifecycle(t *testing.T) {
	e := echo.New()
	store := newSessions(false)
	e.GET("/api/me", store.me)
	e.POST("/auth/logout", store.logout)

	request := func(method, path string, cookie *http.Cookie, origin string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:8180"+path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.Code, want)
		}
		return res
	}

	request(http.MethodGet, "/api/me", nil, "", http.StatusUnauthorized)
	issued := httptest.NewRecorder()
	store.start(e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), issued), profile{ID: "test-user"}, nil)
	cookies := issued.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].Value == "" {
		t.Fatalf("expected an opaque HttpOnly session cookie")
	}
	cookie := cookies[0]
	request(http.MethodGet, "/api/me", cookie, "", http.StatusOK)
	request(http.MethodPost, "/auth/logout", cookie, "https://other.example", http.StatusForbidden)
	request(http.MethodGet, "/api/me", cookie, "", http.StatusOK)
	loggedOut := request(http.MethodPost, "/auth/logout", cookie, "", http.StatusNoContent)
	cleared := loggedOut.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != sessionCookieName || cleared[0].MaxAge >= 0 {
		t.Fatal("expected logout to clear the session cookie")
	}
	request(http.MethodGet, "/api/me", cookie, "", http.StatusUnauthorized)
}
