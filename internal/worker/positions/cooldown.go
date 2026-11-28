package positions

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// requestCooldown хранит время, до которого поездку нельзя опрашивать повторно
type requestCooldown struct {
	mu       sync.Mutex
	until    map[uuid.UUID]time.Time
	interval time.Duration
	now      func() time.Time
}

func newRequestCooldown(
	interval time.Duration,
	now func() time.Time,
) *requestCooldown {
	return &requestCooldown{
		until:    make(map[uuid.UUID]time.Time),
		interval: interval,
		now:      now,
	}
}

// ready проверяет, закончилась ли пауза для поездки
func (c *requestCooldown) ready(tripID uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	until, exists := c.until[tripID]
	if !exists {
		return true
	}

	return !c.now().Before(until)
}

// mark записывает окончание попытки запроса
func (c *requestCooldown) mark(tripID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.until[tripID] = c.now().Add(c.interval)
}

// prune удаляет записи, срок которых закончился
func (c *requestCooldown) prune() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()

	for tripID, until := range c.until {
		if !now.Before(until) {
			delete(c.until, tripID)
		}
	}
}
