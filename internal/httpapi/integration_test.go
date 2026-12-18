package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	authpg "github.com/AhEhIOhYou/go-message/internal/auth/postgres"
	"github.com/AhEhIOhYou/go-message/internal/chats"
	chatpg "github.com/AhEhIOhYou/go-message/internal/chats/postgres"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	wshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/ws"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	msgpg "github.com/AhEhIOhYou/go-message/internal/messages/postgres"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/AhEhIOhYou/go-message/internal/users"
	userpg "github.com/AhEhIOhYou/go-message/internal/users/postgres"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type integrationAPI struct {
	t      *testing.T
	server *httptest.Server
	db     *pgxpool.Pool
}

type account struct{ id, token string }
type object = map[string]any

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL")
	}
	base, err := pgxpool.NewWithConfig(ctx, cfg)
	requireNoError(t, err)
	t.Cleanup(base.Close)

	schema := pgx.Identifier{fmt.Sprintf("messenger_test_%d", time.Now().UnixNano())}.Sanitize()
	_, err = base.Exec(ctx, "CREATE SCHEMA "+schema)
	requireNoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := base.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	cfg = cfg.Copy()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	requireNoError(t, err)
	t.Cleanup(db.Close)

	files, err := filepath.Glob("../../migrations/*.sql")
	requireNoError(t, err)
	if len(files) == 0 {
		t.Fatal("migrations missing")
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		requireNoError(t, err)
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		if _, err := db.Exec(ctx, up); err != nil {
			t.Fatalf("apply %s: %v", path, err)
		}
	}
	return db
}

func startIntegration(t *testing.T) integrationAPI {
	t.Helper()
	db := integrationPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub()
	t.Cleanup(hub.Close)
	token, err := auth.NewJWT(strings.Repeat("a", 32), time.Minute)
	requireNoError(t, err)
	authRepo := authpg.NewUserRepository(db)
	hasher := auth.Argon2idHasher{}
	login, err := auth.NewLoginService(authRepo, hasher)
	requireNoError(t, err)
	messageService := messages.NewService(msgpg.NewRepository(db, false), hub)
	handler, err := httpapi.NewRouter(httpapi.Dependencies{
		Logger: logger, Database: db, Tokens: token,
		Sessions:  authhttp.NewSessions(auth.NewSessions(authpg.NewSessionRepository(db), time.Hour), false),
		Registrar: auth.NewService(authRepo, hasher), Authenticator: login,
		Users: users.NewService(userpg.NewRepository(db)),
		Chats: chats.NewService(chatpg.NewRepository(db), hub), Messages: messageService,
		WebSocket: wshttp.NewHandler(t.Context(), logger, token, messageService, hub),
	})
	requireNoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return integrationAPI{t: t, server: server, db: db}
}

func (api integrationAPI) call(who account, method, path string, body object, status int) object {
	api.t.Helper()
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		requireNoError(api.t, err)
		payload = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(api.t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, api.server.URL+path, payload)
	requireNoError(api.t, err)
	if who.token != "" {
		req.Header.Set("Authorization", "Bearer "+who.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := api.server.Client().Do(req)
	requireNoError(api.t, err)
	defer resp.Body.Close()
	if resp.StatusCode != status {
		raw, _ := io.ReadAll(resp.Body)
		api.t.Fatalf("%s %s => %d, want %d: %s", method, path, resp.StatusCode, status, raw)
	}
	if status == http.StatusNoContent {
		return nil
	}
	if contentType := resp.Header.Get("Content-Type"); contentType != "application/json" {
		api.t.Fatalf("%s %s: Content-Type = %q, want application/json", method, path, contentType)
	}
	var result object
	requireNoError(api.t, json.NewDecoder(resp.Body).Decode(&result))
	return result
}

func (api integrationAPI) register(username string) account {
	api.t.Helper()
	email, password := username+"@example.invalid", "integration password"
	user := api.call(account{}, "POST", "/auth/register", object{
		"email": email, "password": password, "display_name": username,
	}, 201)
	login := api.call(account{}, "POST", "/auth/login", object{"email": email, "password": password}, 200)
	who := account{user["id"].(string), login["access_token"].(string)}
	api.call(who, "PUT", "/me/username", object{"username": username}, 204)
	return who
}

func (api integrationAPI) socket(who account, chat string) *websocket.Conn {
	api.t.Helper()
	ctx, cancel := context.WithTimeout(api.t.Context(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(api.server.URL, "http")+chat+"/ws", nil)
	requireNoError(api.t, err)
	api.t.Cleanup(func() { _ = conn.CloseNow() })
	requireNoError(api.t, wsjson.Write(ctx, conn, object{"type": "auth", "token": who.token}))
	equal(api.t, api.frame(conn)["type"], "ready")
	return conn
}

func (api integrationAPI) frame(conn *websocket.Conn) object {
	api.t.Helper()
	ctx, cancel := context.WithTimeout(api.t.Context(), 5*time.Second)
	defer cancel()
	var frame object
	requireNoError(api.t, wsjson.Read(ctx, conn, &frame))
	return frame
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}
