package events

import (
	"encoding/json"
	"sync"
	"time"
)

type Event struct {
	Type      string `json:"type"`
	Message   string `json:"message,omitempty"`
	Payload   any    `json:"payload,omitempty"`
	Timestamp int64  `json:"ts"`
}

type Bus struct {
	mu   sync.RWMutex
	subs map[chan []byte]struct{}
}

func NewBus() *Bus {
	return &Bus{subs: make(map[chan []byte]struct{})}
}

func (b *Bus) Subscribe() (chan []byte, func()) {
	ch := make(chan []byte, 32)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
}

func (b *Bus) Publish(evType, msg string, payload any) {
	ev := Event{
		Type:      evType,
		Message:   msg,
		Payload:   payload,
		Timestamp: time.Now().UnixMilli(),
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- raw:
		default:
		}
	}
	b.mu.RUnlock()
}
