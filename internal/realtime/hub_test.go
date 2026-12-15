package realtime

import (
	"context"
	"fmt"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/messages"
)

func TestHubDropsOnlySlowSubscriber(t *testing.T) {
	hub := NewHub()
	defer hub.Close()

	slow, unsubscribeSlow := hub.Subscribe(
		"chat-1",
		"slow-user",
		func() {},
	)
	defer unsubscribeSlow()

	fast, unsubscribeFast := hub.Subscribe(
		"chat-1",
		"fast-user",
		func() {},
	)
	defer unsubscribeFast()

	for i := 0; i <= subscriberBuffer; i++ {
		message := messages.Message{
			ID:     fmt.Sprint(i),
			ChatID: "chat-1",
			Body:   "hello",
		}

		hub.MessageCreated(message)

		select {
		case event, open := <-fast:
			if !open || event.Message.ID != message.ID {
				t.Fatalf("fast subscriber received: %#v, open=%v", event, open)
			}

		default:
			t.Fatal("fast subscriber did not receive published event")
		}
	}

	for i := 0; i < subscriberBuffer; i++ {
		select {
		case event, open := <-slow:
			if !open || event.Message.ID != fmt.Sprint(i) {
				t.Fatalf("buffered event %d: %#v, open=%v", i, event, open)
			}

		default:
			t.Fatalf("buffered event %d is missing", i)
		}
	}

	select {
	case _, open := <-slow:
		if open {
			t.Fatal("slow subscriber is still subscribed")
		}

	default:
		t.Fatal("slow subscriber channel was not closed")
	}

	hub.MessageCreated(messages.Message{
		ID:     "after-disconnect",
		ChatID: "chat-1",
	})

	select {
	case event, open := <-fast:
		if !open || event.Message.ID != "after-disconnect" {
			t.Fatalf("fast subscriber stopped receiving: %#v", event)
		}

	default:
		t.Fatal("fast subscriber did not receive the next event")
	}
}

func TestHubRevokesAllConnectionsOfMember(t *testing.T) {
	hub := NewHub()
	defer hub.Close()

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()

	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()

	otherCtx, cancelOther := context.WithCancel(context.Background())
	defer cancelOther()

	_, unsubscribeFirst := hub.Subscribe(
		"chat-1",
		"removed-user",
		cancelFirst,
	)
	defer unsubscribeFirst()

	_, unsubscribeSecond := hub.Subscribe(
		"chat-1",
		"removed-user",
		cancelSecond,
	)
	defer unsubscribeSecond()

	otherEvents, unsubscribeOther := hub.Subscribe(
		"chat-1",
		"other-user",
		cancelOther,
	)
	defer unsubscribeOther()

	hub.MemberRemoved("chat-1", "removed-user")

	if firstCtx.Err() != context.Canceled {
		t.Fatal("first connection was not canceled")
	}

	if secondCtx.Err() != context.Canceled {
		t.Fatal("second connection was not canceled")
	}

	if otherCtx.Err() != nil {
		t.Fatal("another user was canceled")
	}

	hub.MessageCreated(messages.Message{
		ID:     "after-removal",
		ChatID: "chat-1",
		Body:   "hello",
	})

	select {
	case event, open := <-otherEvents:
		if !open || event.Message.ID != "after-removal" {
			t.Fatalf("unexpected event: %#v, open=%v", event, open)
		}

	default:
		t.Fatal("remaining member did not receive the message")
	}
}
