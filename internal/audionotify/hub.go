package audionotify

import "sync"

// Hub передаёт подписчикам сигнал, что статус аудиофайла изменился.
// В канал кладётся не сам статус, а факт изменения: читатель забирает актуальное состояние из базы.
type Hub struct {
	mu   sync.Mutex
	subs map[int]map[chan struct{}]struct{}
}

func New() *Hub {
	return &Hub{
		subs: make(map[int]map[chan struct{}]struct{}),
	}
}

func (h *Hub) Publish(audioID int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[audioID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *Hub) Subscribe(audioID int) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[audioID] == nil {
		h.subs[audioID] = make(map[chan struct{}]struct{})
	}
	h.subs[audioID][ch] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		subs := h.subs[audioID]
		if subs == nil {
			return
		}
		delete(subs, ch)
		if len(subs) == 0 {
			delete(h.subs, audioID)
		}
	}
	return ch, unsubscribe
}
