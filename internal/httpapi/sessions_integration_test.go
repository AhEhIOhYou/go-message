package httpapi_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMessengerSessions(t *testing.T) {
	api := startIntegration(t)
	api.register("alice")

	post := func(path, body string, cookie *http.Cookie, status int) *http.Cookie {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, api.server.URL+path, strings.NewReader(body))
		requireNoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := api.server.Client().Do(req)
		requireNoError(t, err)
		defer resp.Body.Close()

		if resp.StatusCode != status {
			content, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s: status = %d, want %d: %s", path, resp.StatusCode, status, content)
		}
		equal(t, resp.Header.Get("Cache-Control"), "no-store")
		for _, cookie := range resp.Cookies() {
			if cookie.Name == "messenger_refresh" {
				return cookie
			}
		}
		return nil
	}

	original := post("/auth/login", `{"email":"alice@example.invalid","password":"integration password"}`, nil, 200)
	if original == nil || !original.HttpOnly || original.SameSite != http.SameSiteStrictMode ||
		original.Path != "/auth/" || original.MaxAge <= 0 {
		t.Fatal("login did not set a persistent HttpOnly refresh cookie")
	}

	updated := post("/auth/refresh", "{}", original, 200)
	if updated == nil || updated.Value == original.Value || !updated.Expires.Equal(original.Expires) {
		t.Fatal("refresh did not rotate the cookie with the same expiration")
	}
	equal(t, post("/auth/refresh", "{}", original, 401), (*http.Cookie)(nil))
	expired := post("/auth/logout", "{}", updated, 204)
	if expired == nil || expired.MaxAge >= 0 {
		t.Fatal("logout did not remove the cookie")
	}
	post("/auth/refresh", "{}", updated, 401)
	post("/auth/logout", "{}", nil, 204)
}
