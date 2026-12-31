package server

import (
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

type agentLimit struct {
	count  int
	period time.Duration
}

var (
	agentWriteLimits  = []agentLimit{{60, time.Minute}, {600, time.Hour}}
	agentDeleteLimits = []agentLimit{{30, time.Hour}}
)

type agentHistory struct {
	writes  []time.Time
	deletes []time.Time
}

type agentLimiter struct {
	mu      sync.Mutex
	history map[uuid.UUID]*agentHistory
}

func newAgentLimiter() *agentLimiter {
	return &agentLimiter{history: make(map[uuid.UUID]*agentHistory)}
}

func (l *agentLimiter) allow(id uuid.UUID, method string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	history := l.history[id]
	if history == nil {
		l.forgetIdle(now)
		history = &agentHistory{}
		l.history[id] = history
	}
	history.writes = since(history.writes, now.Add(-time.Hour))
	history.deletes = since(history.deletes, now.Add(-time.Hour))
	wait := waitFor(history.writes, agentWriteLimits, now)
	if method == http.MethodDelete {
		wait = max(wait, waitFor(history.deletes, agentDeleteLimits, now))
	}
	if wait > 0 {
		return false, wait
	}
	history.writes = append(history.writes, now)
	if method == http.MethodDelete {
		history.deletes = append(history.deletes, now)
	}
	return true, 0
}

func (l *agentLimiter) forgetIdle(now time.Time) {
	for id, history := range l.history {
		if len(since(history.writes, now.Add(-time.Hour))) == 0 {
			delete(l.history, id)
		}
	}
}

func since(times []time.Time, start time.Time) []time.Time {
	for index, at := range times {
		if at.After(start) {
			return times[index:]
		}
	}
	return nil
}

func waitFor(times []time.Time, limits []agentLimit, now time.Time) time.Duration {
	wait := time.Duration(0)
	for _, limit := range limits {
		if len(times) >= limit.count {
			wait = max(wait, times[len(times)-limit.count].Add(limit.period).Sub(now))
		}
	}
	return wait
}
