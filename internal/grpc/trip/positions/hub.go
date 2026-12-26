package positions

import (
	"sync"

	"github.com/google/uuid"

	"github.com/verdex4/go-course-avito/internal/model"
)

const defaultBufSize = 16

type Hub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID][]*subscription
}

type subscription struct {
	ch   chan *model.TripPosition
	once sync.Once
}

func NewHub() *Hub {
	return &Hub{
		subscribers: make(map[uuid.UUID][]*subscription),
	}
}

func (h *Hub) Subscribe(tripID uuid.UUID, bufSize int) (<-chan *model.TripPosition, func()) {
	if bufSize <= 0 {
		bufSize = defaultBufSize
	}

	sub := &subscription{
		ch: make(chan *model.TripPosition, bufSize),
	}

	h.mu.Lock()
	h.subscribers[tripID] = append(h.subscribers[tripID], sub)
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.removeSub(tripID, sub)
		sub.close()
	}

	return sub.ch, unsubscribe
}

func (h *Hub) Publish(tripID uuid.UUID, pos *model.TripPosition) {
	h.mu.Lock()
	subs := h.subscribers[tripID]
	snapshot := make([]*subscription, len(subs))
	copy(snapshot, subs)
	h.mu.Unlock()

	var slow []*subscription
	for _, sub := range snapshot {
		select {
		case sub.ch <- pos:
		default:
			slow = append(slow, sub)
		}
	}

	if len(slow) > 0 {
		h.mu.Lock()
		for _, sub := range slow {
			h.removeSub(tripID, sub)
			sub.close()
		}
		h.mu.Unlock()
	}
}

func (h *Hub) CloseTrip(tripID uuid.UUID) {
	h.mu.Lock()
	subs := h.subscribers[tripID]
	delete(h.subscribers, tripID)
	h.mu.Unlock()

	for _, sub := range subs {
		sub.close()
	}
}

func (h *Hub) removeSub(tripID uuid.UUID, target *subscription) {
	subs := h.subscribers[tripID]
	for i, s := range subs {
		if s == target {
			h.subscribers[tripID] = append(subs[:i], subs[i+1:]...)
			if len(h.subscribers[tripID]) == 0 {
				delete(h.subscribers, tripID)
			}
			return
		}
	}
}

func (s *subscription) close() {
	s.once.Do(func() {
		close(s.ch)
	})
}
