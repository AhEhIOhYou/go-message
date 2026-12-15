package realtime

import (
	"context"
	"sync"

	"github.com/AhEhIOhYou/go-message/internal/messages"
)

const subscriberBuffer = 32

const (
	EventMessageCreated = "message.created"
	EventMessageUpdated = "message.updated"
	EventReadUpdated    = "read.updated"
)

type Event struct {
	Type    string
	Message messages.Message
	Read    messages.ReadState
}

type Hub struct {
	mu     sync.Mutex
	rooms  map[string]map[chan Event]subscriber
	closed bool
}

type subscriber struct {
	userID string
	cancel context.CancelFunc
}

func NewHub() *Hub {
	return &Hub{
		rooms: make(map[string]map[chan Event]subscriber),
	}
}

func (h *Hub) Subscribe(
	chatID, userID string,
	cancel context.CancelFunc,
) (<-chan Event, func()) {
	queue := make(chan Event, subscriberBuffer)

	h.mu.Lock()

	if h.closed {
		close(queue)
		h.mu.Unlock()

		cancel()

		return queue, func() {}
	}

	if h.rooms[chatID] == nil {
		h.rooms[chatID] = make(map[chan Event]subscriber)
	}

	h.rooms[chatID][queue] = subscriber{
		userID: userID,
		cancel: cancel,
	}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		subscribers := h.rooms[chatID]

		if _, exists := subscribers[queue]; !exists {
			return
		}

		delete(subscribers, queue)
		close(queue)

		if len(subscribers) == 0 {
			delete(h.rooms, chatID)
		}
	}

	return queue, unsubscribe
}

func (h *Hub) MemberRemoved(chatID, userID string) {
	var cancellations []context.CancelFunc

	h.mu.Lock()

	subscribers := h.rooms[chatID]

	for queue, subscription := range subscribers {
		if subscription.userID != userID {
			continue
		}

		delete(subscribers, queue)
		close(queue)

		cancellations = append(
			cancellations,
			subscription.cancel,
		)
	}

	if len(subscribers) == 0 {
		delete(h.rooms, chatID)
	}

	h.mu.Unlock()

	for _, cancel := range cancellations {
		cancel()
	}
}

func (h *Hub) MessageCreated(message messages.Message) {
	h.publish(message.ChatID, Event{
		Type:    EventMessageCreated,
		Message: message,
	})
}

func (h *Hub) MessageUpdated(message messages.Message) {
	h.publish(message.ChatID, Event{
		Type:    EventMessageUpdated,
		Message: message,
	})
}

func (h *Hub) ReadUpdated(state messages.ReadState) {
	h.publish(state.ChatID, Event{
		Type: EventReadUpdated,
		Read: state,
	})
}

func (h *Hub) publish(chatID string, event Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	subscribers := h.rooms[chatID]

	for queue := range subscribers {
		select {
		case queue <- event:
		default:
			delete(subscribers, queue)
			close(queue)
		}
	}

	if len(subscribers) == 0 {
		delete(h.rooms, chatID)
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}

	h.closed = true

	for chatID, subscribers := range h.rooms {
		for queue := range subscribers {
			close(queue)
		}

		delete(h.rooms, chatID)
	}
}
