package realtime

import (
	"context"
	"sync"
)

// Client — одне WebSocket-з'єднання. Хаб кладе повідомлення в send,
// а writeLoop обробника відправляє їх у сокет.
type Client struct {
	send chan []byte
}

const clientBuffer = 16

func NewClient() *Client {
	return &Client{send: make(chan []byte, clientBuffer)}
}

// trySend не блокує хаб: якщо клієнт не встигає читати, повідомлення пропускається.
// Для pet.updated це не страшно — наступна подія все одно містить повний стан.
func (c *Client) trySend(msg []byte) {
	select {
	case c.send <- msg:
	default:
	}
}

// Hub тримає одну підписку на брокер (Redis) на кожен канал у цьому екземплярі API
// і розсилає отримані повідомлення всім локальним клієнтам цього каналу.
// Так подія, опублікована будь-яким екземпляром, доходить до клієнтів на всіх інших.
type Hub struct {
	broker Broker

	mu     sync.Mutex
	topics map[string]*hubTopic
}

type hubTopic struct {
	clients map[*Client]bool
	stop    func()
}

func NewHub(b Broker) *Hub {
	return &Hub{broker: b, topics: make(map[string]*hubTopic)}
}

func (h *Hub) Join(topic string, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.topics[topic]
	if !ok {
		msgs, stop := h.broker.Subscribe(context.Background(), topic)
		t = &hubTopic{clients: make(map[*Client]bool), stop: stop}
		h.topics[topic] = t
		go h.fanout(t, msgs)
	}
	t.clients[c] = true
}

func (h *Hub) Leave(topic string, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.topics[topic]
	if !ok {
		return
	}
	delete(t.clients, c)
	if len(t.clients) == 0 {
		t.stop()
		delete(h.topics, topic)
	}
}

func (h *Hub) LeaveAll(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, t := range h.topics {
		if !t.clients[c] {
			continue
		}
		delete(t.clients, c)
		if len(t.clients) == 0 {
			t.stop()
			delete(h.topics, name)
		}
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, t := range h.topics {
		t.stop()
		delete(h.topics, name)
	}
}

// fanout працює, доки брокер не закриє канал msgs (після stop()).
func (h *Hub) fanout(t *hubTopic, msgs <-chan []byte) {
	for msg := range msgs {
		h.mu.Lock()
		for c := range t.clients {
			c.trySend(msg)
		}
		h.mu.Unlock()
	}
}
