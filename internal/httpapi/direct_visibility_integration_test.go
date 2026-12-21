package httpapi_test

import "testing"

func TestMessengerDirectVisibility(t *testing.T) {
	api := startIntegration(t)
	alice, boris, carol := api.register("alice"), api.register("boris"), api.register("carol")

	chatID := api.call(alice, "POST", "/chats/direct", object{"user_id": boris.id}, 200)["id"]
	_, err := api.db.Exec(t.Context(), `
		UPDATE chat_members SET direct_opened = false WHERE chat_id = $1::uuid
	`, chatID)
	requireNoError(t, err)
	equal(t, len(api.call(alice, "GET", "/chats", nil, 200)["items"].([]any)), 1)
	equal(t, len(api.call(boris, "GET", "/chats", nil, 200)["items"].([]any)), 0)

	path := "/chats/" + chatID.(string) + "/messages"
	message := api.call(alice, "POST", path, object{
		"client_message_id": "11111111-1111-4111-8111-111111111111",
		"body":              "Первое сообщение",
	}, 201)
	items := api.call(boris, "GET", "/chats", nil, 200)["items"].([]any)
	equal(t, len(items), 1)
	equal(t, items[0].(object)["id"], chatID)

	api.call(alice, "DELETE", path+"/"+message["id"].(string), nil, 204)
	equal(t, len(api.call(boris, "GET", "/chats", nil, 200)["items"].([]any)), 1)

	emptyID := api.call(alice, "POST", "/chats/direct", object{"user_id": carol.id}, 200)["id"]
	equal(t, len(api.call(carol, "GET", "/chats", nil, 200)["items"].([]any)), 0)
	equal(t, api.call(carol, "POST", "/chats/direct", object{"user_id": alice.id}, 200)["id"], emptyID)
	items = api.call(carol, "GET", "/chats", nil, 200)["items"].([]any)
	equal(t, len(items), 1)
	equal(t, items[0].(object)["id"], emptyID)
}
