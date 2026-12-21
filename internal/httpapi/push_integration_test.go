package httpapi_test

import (
	"testing"

	notificationspostgres "github.com/AhEhIOhYou/go-message/internal/notifications/postgres"
)

func TestMessengerPushPreview(t *testing.T) {
	api := startIntegration(t)
	sender, reader := api.register("sender"), api.register("reader")
	chatID := api.call(sender, "POST", "/chats/direct", object{"user_id": reader.id}, 200)["id"].(string)

	_, err := api.db.Exec(t.Context(), `
		INSERT INTO push_subscriptions (endpoint, session_id, p256dh, auth_key)
		SELECT 'https://fcm.googleapis.com/test-preview', id, 'test-key', 'test-auth'
		FROM auth_sessions
		WHERE user_id = $1::uuid
	`, reader.id)
	requireNoError(t, err)

	path := "/chats/" + chatID + "/messages"
	messageID := api.call(sender, "POST", path, object{
		"client_message_id": "11111111-1111-4111-8111-111111111111",
		"body":              "Текст уведомления",
	}, 201)["id"].(string)
	repo := notificationspostgres.NewRepository(api.db)

	targets, err := repo.Targets(t.Context(), chatID, messageID, "")
	requireNoError(t, err)
	equal(t, len(targets), 1)
	equal(t, targets[0].Body, "Текст уведомления")

	api.call(sender, "PATCH", path+"/"+messageID, object{"body": "Изменённый текст"}, 200)
	targets, err = repo.Targets(t.Context(), chatID, messageID, "")
	requireNoError(t, err)
	equal(t, len(targets), 1)
	equal(t, targets[0].Body, "Изменённый текст")

	login := api.call(account{}, "POST", "/auth/login", object{
		"email": "reader@example.invalid", "password": "integration password",
	}, 200)
	desktop := account{reader.id, login["access_token"].(string)}
	api.call(desktop, "PUT", "/chats/"+chatID+"/read", object{"message_id": messageID}, 200)
	targets, err = repo.Targets(t.Context(), chatID, messageID, "")
	requireNoError(t, err)
	equal(t, len(targets), 0)

	messageID = api.call(sender, "POST", path, object{
		"client_message_id": "22222222-2222-4222-8222-222222222222",
		"body":              "Непрочитанное сообщение",
	}, 201)["id"].(string)
	targets, err = repo.Targets(t.Context(), chatID, messageID, "")
	requireNoError(t, err)
	equal(t, len(targets), 1)

	api.call(sender, "DELETE", path+"/"+messageID, nil, 204)
	targets, err = repo.Targets(t.Context(), chatID, messageID, "")
	requireNoError(t, err)
	equal(t, len(targets), 0)
}
