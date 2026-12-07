package realtime

import (
	"sync"

	"github.com/AhEhIOhYou/go-message/internal/messages"
)

const subscriberBuffer = 32

type Event struct {
	Type    string
	Message messages.Message
}

type Hub struct {
	mu     sync.Mutex
	rooms  map[string]map[chan Event]struct{}
	closed bool
}

func NewHub() *Hub {
	return &Hub{
		rooms: make(map[string]map[chan Event]struct{}),
	}
}

func (h *Hub) Subscribe(chatID string) (<-chan Event, func()) {
	queue := make(chan Event, subscriberBuffer)

	h.mu.Lock()

	if h.closed {
		close(queue)
		h.mu.Unlock()

		return queue, func() {}
	}

	if h.rooms[chatID] == nil {
		h.rooms[chatID] = make(map[chan Event]struct{})
	}

	h.rooms[chatID][queue] = struct{}{}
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

func (h *Hub) MessageCreated(message messages.Message) {
	event := Event{
		Type:    "message.created",
		Message: message,
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	subscribers := h.rooms[message.ChatID]

	for queue := range subscribers {
		select {
		case queue <- event:
		default:
			delete(subscribers, queue)
			close(queue)
		}
	}

	if len(subscribers) == 0 {
		delete(h.rooms, message.ChatID)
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
