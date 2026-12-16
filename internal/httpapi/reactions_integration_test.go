package httpapi_test

import "testing"

func TestMessengerReactions(t *testing.T) {
	api := startIntegration(t)
	alice := api.register("alice")
	boris := api.register("boris")
	outsider := api.register("outsider")

	chat := "/chats/" + api.call(alice, "POST", "/chats/direct", object{"user_id": boris.id}, 200)["id"].(string)
	history := chat + "/messages"
	created := api.call(alice, "POST", history, object{
		"client_message_id": "11111111-1111-4111-8111-111111111111",
		"body":              "Реакции",
	}, 201)
	equal(t, len(created["reactions"].([]any)), 0)
	path := history + "/" + created["id"].(string)
	aliceSocket, borisSocket := api.socket(alice, chat), api.socket(boris, chat)

	summary := func(t *testing.T, message object, kind string, count float64, mine bool) {
		t.Helper()
		for _, raw := range message["reactions"].([]any) {
			reaction := raw.(object)
			if reaction["kind"] == kind {
				equal(t, len(reaction), 3)
				equal(t, reaction["count"], count)
				equal(t, reaction["mine"], mine)
				return
			}
		}
		t.Fatalf("missing %s: %v", kind, message["reactions"])
	}

	like := path + "/reactions/like"
	api.call(outsider, "PUT", like, nil, 404)
	group := api.call(alice, "POST", "/chats/groups", object{"title": "Другой чат"}, 201)
	other := "/chats/" + group["id"].(string) + "/messages/" + created["id"].(string) + "/reactions/like"
	api.call(alice, "PUT", other, nil, 404)
	bad := api.call(alice, "PUT", path+"/reactions/unknown", nil, 400)
	equal(t, bad["field"], "reaction")

	first := api.call(alice, "PUT", like, nil, 200)
	summary(t, first, "like", 1, true)
	repeat := api.call(alice, "PUT", like, nil, 200)
	equal(t, repeat["version"], first["version"])
	fromAlice, fromBoris := api.frame(aliceSocket), api.frame(borisSocket)
	equal(t, fromAlice["type"], "message.updated")
	equal(t, fromBoris["type"], "message.updated")
	summary(t, fromAlice["message"].(object), "like", 1, true)
	summary(t, fromBoris["message"].(object), "like", 1, false)

	second := api.call(boris, "PUT", like, nil, 200)
	summary(t, second, "like", 2, true)
	equal(t, api.frame(aliceSocket)["message"].(object)["version"], second["version"])
	equal(t, api.frame(borisSocket)["message"].(object)["version"], second["version"])

	laugh := path + "/reactions/laugh"
	laughed := api.call(alice, "PUT", laugh, nil, 200)
	summary(t, laughed, "like", 2, true)
	summary(t, laughed, "laugh", 1, true)
	equal(t, api.frame(aliceSocket)["message"].(object)["version"], laughed["version"])
	equal(t, api.frame(borisSocket)["message"].(object)["version"], laughed["version"])

	remaining := api.call(alice, "DELETE", like, nil, 200)
	summary(t, remaining, "like", 1, false)
	equal(t, api.call(alice, "DELETE", like, nil, 200)["version"], remaining["version"])
	equal(t, api.frame(aliceSocket)["message"].(object)["version"], remaining["version"])
	equal(t, api.frame(borisSocket)["message"].(object)["version"], remaining["version"])

	t.Run("edit and last removal", func(t *testing.T) {
		t.Run("edit", func(t *testing.T) {
			t.Parallel()
			client := api
			client.t = t
			client.call(alice, "PATCH", path, object{"body": "Изменено"}, 200)
		})
		t.Run("remove", func(t *testing.T) {
			t.Parallel()
			client := api
			client.t = t
			client.call(boris, "DELETE", like, nil, 200)
		})
	})
	current := api.call(boris, "GET", history, nil, 200)["items"].([]any)[0].(object)
	equal(t, current["version"], remaining["version"].(float64)+2)
	equal(t, current["seq"], created["seq"])
	equal(t, current["body"], "Изменено")
	equal(t, len(current["reactions"].([]any)), 1)
	summary(t, current, "laugh", 1, false)
	firstUpdate := api.frame(borisSocket)["message"].(object)
	lastUpdate := api.frame(borisSocket)["message"].(object)
	if firstUpdate["version"].(float64) > lastUpdate["version"].(float64) {
		lastUpdate = firstUpdate
	}
	equal(t, lastUpdate["version"], current["version"])
	equal(t, lastUpdate["body"], current["body"])
	equal(t, len(lastUpdate["reactions"].([]any)), 1)
	summary(t, lastUpdate, "laugh", 1, false)

	api.call(alice, "DELETE", path, nil, 204)
	api.call(boris, "PUT", like, nil, 404)
	deleted := api.call(boris, "GET", history, nil, 200)["items"].([]any)[0].(object)
	equal(t, len(deleted["reactions"].([]any)), 0)
}
