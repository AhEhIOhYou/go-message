package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMessengerGroups(t *testing.T) {
	api := startIntegration(t)
	admin := api.register("admin_user")
	member := api.register("member_user")
	found := api.call(admin, "GET", "/users?q=member", nil, 200)["items"].([]any)
	equal(t, found[0].(object)["id"], member.id)

	group := api.call(admin, "POST", "/chats/groups", object{"title": "Проект"}, 201)
	chat := "/chats/" + group["id"].(string)
	target := object{"user_id": member.id}
	api.call(member, "GET", chat+"/members", nil, 404)
	api.call(admin, "POST", chat+"/members", target, 204)
	socket := api.socket(member, chat)
	api.call(member, "PATCH", chat, object{"title": "Без прав"}, 403)
	api.call(member, "DELETE", chat+"/members/"+admin.id, nil, 403)

	api.call(admin, "PUT", chat+"/members/"+member.id+"/admin", nil, 204)
	api.call(member, "PATCH", chat, object{"title": "Новая группа"}, 204)
	chats := api.call(admin, "GET", "/chats", nil, 200)["items"].([]any)
	equal(t, chats[0].(object)["title"], "Новая группа")
	api.call(member, "DELETE", chat+"/members/"+member.id, nil, 204)
	api.call(member, "GET", chat+"/members", nil, 404)
	api.call(member, "GET", chat+"/messages", nil, 404)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var event object
	err := wsjson.Read(ctx, socket, &event)
	if err == nil || websocket.CloseStatus(err) == -1 && ctx.Err() != nil {
		t.Fatalf("removed member's socket stayed open: event=%v err=%v", event, err)
	}
	equal(t, len(api.call(admin, "GET", chat+"/members", nil, 200)["items"].([]any)), 1)
}
