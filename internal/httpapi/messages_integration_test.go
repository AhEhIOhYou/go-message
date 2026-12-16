package httpapi_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/coder/websocket/wsjson"
)

func TestMessengerMessages(t *testing.T) {
	api := startIntegration(t)
	sender, reader := api.register("alice"), api.register("boris")
	opened := api.call(sender, "POST", "/chats/direct", object{"user_id": reader.id}, 200)
	chat := "/chats/" + opened["id"].(string)
	path := chat + "/messages"
	a, b := api.socket(sender, chat), api.socket(reader, chat)

	input := object{
		"client_message_id": "11111111-1111-4111-8111-111111111111",
		"body":              "первое 100% сообщение",
	}
	api.call(sender, "POST", path, input, 201)
	// Drain the first broadcast, one per subscribed socket.
	equal(t, api.frame(a)["type"], "message.created")
	equal(t, api.frame(b)["type"], "message.created")

	input = object{
		"client_message_id": "22222222-2222-4222-8222-222222222222",
		"body":              "исходный текст", "type": "message.send", "request_id": "send-second",
	}
	requireNoError(t, wsjson.Write(t.Context(), a, input))
	first, second := api.frame(a), api.frame(a)
	if first["type"] != "message.created" {
		first, second = second, first
	}
	equal(t, first["type"], "message.created")
	equal(t, second["type"], "message.accepted")
	equal(t, second["request_id"], "send-second")
	created := api.frame(b)
	equal(t, created["type"], "message.created")
	message := created["message"].(object)
	id := message["id"].(string)
	equal(t, message["seq"], float64(2))
	equal(t, message["version"], float64(1))
	equal(t, second["message"].(object)["id"], id)

	readBody := object{"message_id": id}
	equal(t, api.call(reader, "PUT", chat+"/read", readBody, 200)["last_read_seq"], float64(2))
	for _, frame := range []object{api.frame(a), api.frame(b)} {
		equal(t, frame["type"], "read.updated")
		equal(t, frame["read"].(object)["user_id"], reader.id)
	}

	api.call(reader, "PATCH", path+"/"+id, object{"body": "чужая правка"}, 404)
	edited := api.call(sender, "PATCH", path+"/"+id, object{"body": "правка"}, 200)
	equal(t, edited["version"], float64(2))
	equal(t, edited["seq"], float64(2))
	equal(t, api.frame(a)["type"], "message.updated")
	equal(t, api.frame(b)["message"].(object)["body"], "правка")
	retry := object{"client_message_id": input["client_message_id"], "body": input["body"]}
	equal(t, api.call(sender, "POST", path, retry, 200)["id"], id)
	api.call(sender, "POST", path, object{"client_message_id": input["client_message_id"], "body": "правка"}, 409)

	api.call(sender, "DELETE", path+"/"+id, nil, 204)
	equal(t, api.frame(a)["type"], "message.updated")
	removed := api.frame(b)["message"].(object)
	equal(t, removed["version"], float64(3))
	equal(t, removed["body"], "")
	if removed["deleted_at"] == nil {
		t.Fatal("removed message has no deleted_at")
	}
	equal(t, api.call(sender, "POST", path, retry, 200)["body"], "")
	api.call(sender, "PATCH", path+"/"+id, object{"body": "новый текст"}, 404)

	history := api.call(reader, "GET", path+"?limit=1", nil, 200)
	equal(t, history["next_before"], id)
	older := api.call(reader, "GET", path+"?before="+id, nil, 200)["items"].([]any)
	equal(t, len(older), 1)
	equal(t, older[0].(object)["seq"], float64(1))
	equal(t, len(api.call(reader, "GET", path+"?q=правка", nil, 200)["items"].([]any)), 0)
	equal(t, len(api.call(reader, "GET", path+"?q=100%25", nil, 200)["items"].([]any)), 1)
	summary := api.call(reader, "GET", "/chats", nil, 200)["items"].([]any)[0].(object)
	equal(t, summary["unread_count"], float64(0))
	equal(t, summary["last_message"].(object)["seq"], float64(1))
}

func TestMessengerConcurrentRetry(t *testing.T) {
	api := startIntegration(t)
	sender, reader := api.register("sender"), api.register("reader")
	chat := "/chats/" + api.call(sender, "POST", "/chats/direct", object{"user_id": reader.id}, 200)["id"].(string)
	tabA, tabB, recipient := api.socket(sender, chat), api.socket(sender, chat), api.socket(reader, chat)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	results := make(chan error, 2)
	for i, tab := range []*websocket.Conn{tabA, tabB} {
		go func() {
			results <- wsjson.Write(ctx, tab, object{
				"type": "message.send", "request_id": fmt.Sprintf("attempt-%d", i),
				"client_message_id": "33333333-3333-4333-8333-333333333333",
				"body":              "одно сообщение из двух вкладок",
			})
		}()
	}
	requireNoError(t, <-results)
	requireNoError(t, <-results)
	created := api.frame(recipient)
	equal(t, created["type"], "message.created")
	id := created["message"].(object)["id"]
	for _, tab := range []*websocket.Conn{tabA, tabB} {
		first, second := api.frame(tab), api.frame(tab)
		if first["type"] == "message.created" {
			first, second = second, first
		}
		equal(t, first["type"], "message.accepted")
		equal(t, second["type"], "message.created")
		equal(t, first["message"].(object)["id"], id)
	}
	api.call(sender, "POST", chat+"/messages", object{
		"client_message_id": "44444444-4444-4444-8444-444444444444",
		"body":              "следующее",
	}, 201)
	equal(t, api.frame(recipient)["message"].(object)["seq"], float64(2))
}
