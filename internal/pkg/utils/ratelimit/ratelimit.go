package ratelimit

import (
	"sync"
	"time"

	uuid "github.com/satori/go.uuid"
	"golang.org/x/time/rate"
)

type Limiter struct {
	mu        sync.Mutex
	limit     rate.Limit
	burst     int
	idleTTL   time.Duration
	users     map[uuid.UUID]*userLimiter
	lastSweep time.Time
	now       func() time.Time
}

type userLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func New(limit rate.Limit, burst int, idleTTL time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		burst:   burst,
		idleTTL: idleTTL,
		users:   make(map[uuid.UUID]*userLimiter),
		now:     time.Now,
	}
}

func (l *Limiter) Wait(userID uuid.UUID) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

	user, ok := l.users[userID]
	if !ok {
		user = &userLimiter{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.users[userID] = user
	}
	user.lastSeen = now

	reservation := user.limiter.ReserveN(now, 1)
	delay := reservation.DelayFrom(now)
	if delay > 0 {
		reservation.CancelAt(now)
	}

	return delay
}

func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.idleTTL {
		return
	}
	l.lastSweep = now

	for userID, user := range l.users {
		if now.Sub(user.lastSeen) >= l.idleTTL {
			delete(l.users, userID)
		}
	}
}
