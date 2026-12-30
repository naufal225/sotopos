package realtime

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const subscriberBufferSize = 32

type Event struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	TenantID  *string   `json:"tenant_id,omitempty"`
	Payload   any       `json:"payload"`
	CreatedAt time.Time `json:"created_at"`
}

type subscriber struct {
	tenantID *uuid.UUID // nil = PLATFORM_ADMIN (menerima semua event)
	ch       chan Event
}

type Broker struct {
	mu   sync.RWMutex
	subs map[*subscriber]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		subs: make(map[*subscriber]struct{}),
	}
}

func (b *Broker) Subscribe(tenantID *uuid.UUID) (<-chan Event, func()) {
	var copied *uuid.UUID
	if tenantID != nil && *tenantID != uuid.Nil {
		v := *tenantID
		copied = &v
	}
	sub := &subscriber{
		tenantID: copied,
		ch:       make(chan Event, subscriberBufferSize),
	}

	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if _, ok := b.subs[sub]; ok {
			delete(b.subs, sub)
			close(sub.ch)
		}
		b.mu.Unlock()
	}
	return sub.ch, cancel
}

// Publish non-blocking agar client SSE yang lambat tidak pernah menahan checkout/sync.
func (b *Broker) Publish(tenantID uuid.UUID, eventType string, payload any) {
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	var tidStr *string
	if tenantID != uuid.Nil {
		s := tenantID.String()
		tidStr = &s
	}
	ev := Event{
		ID:        id.String(),
		Type:      eventType,
		TenantID:  tidStr,
		Payload:   payload,
		CreatedAt: time.Now().UTC(),
	}

	b.mu.RLock()
	defer b.mu.RUnlock()
	for sub := range b.subs {
		if sub.tenantID != nil && *sub.tenantID != tenantID {
			continue
		}
		select {
		case sub.ch <- ev:
		default:
			// Buffer penuh: drop event untuk subscriber lambat.
		}
	}
}