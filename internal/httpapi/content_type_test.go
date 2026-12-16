package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
)

func testAccessToken(t *testing.T) (*auth.JWT, string) {
	t.Helper()

	tokens, err := auth.NewJWT(strings.Repeat("test-key", 8), time.Minute)
	if err != nil {
		t.Fatalf("create test JWT: %v", err)
	}
	accessToken, err := tokens.Issue("test-user-id")
	if err != nil {
		t.Fatalf("issue test token: %v", err)
	}
	return tokens, accessToken
}

func TestJSONRoutesRejectUnsupportedContentType(t *testing.T) {
	tokens, accessToken := testAccessToken(t)
	router := newTestRouter(t, httpapi.Dependencies{Tokens: tokens})

	for _, path := range []string{
		"/auth/register",
		"/auth/login",
		"/chats/groups",
		"/chats/direct",
		"/chats/chat-id/messages",
	} {
		for _, contentType := range []string{"", "text/plain", "application/json; charset="} {
			t.Run(path+"/"+contentType, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
				request.Header.Set("Authorization", "Bearer "+accessToken)
				if contentType != "" {
					request.Header.Set("Content-Type", contentType)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)

				if response.Code != http.StatusUnsupportedMediaType {
					t.Fatalf("status = %d, want 415", response.Code)
				}
				var body struct {
					Error string `json:"error"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode error response: %v", err)
				}
				if body.Error != "Content-Type must be application/json" {
					t.Fatalf("unexpected response: %s", response.Body.String())
				}
			})
		}
	}
}

func TestProtectedJSONRoutesAuthenticateBeforeContentType(t *testing.T) {
	router := newTestRouter(t, httpapi.Dependencies{})
	for _, path := range []string{"/chats/groups", "/chats/direct", "/chats/chat-id/messages"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", response.Code)
			}
			if response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("missing Bearer authentication challenge")
			}
		})
	}
}

func TestMeUsesAuthenticatedContextWithoutContentType(t *testing.T) {
	tokens, accessToken := testAccessToken(t)
	router := newTestRouter(t, httpapi.Dependencies{
		Tokens: tokens,
		Users:  meProfileService{},
	})
	request := httptest.NewRequest(http.MethodGet, "/me", nil)
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode current user: %v", err)
	}
	if body.ID != "test-user-id" {
		t.Fatalf("user ID = %q, want test-user-id", body.ID)
	}
}
