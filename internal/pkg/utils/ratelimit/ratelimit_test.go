package ratelimit

import (
	"testing"
	"time"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"
)

func newTestLimiter() (*Limiter, *time.Time) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	l := New(rate.Limit(1), 3, 10*time.Minute)
	l.now = func() time.Time { return now }
	return l, &now
}

func TestWaitBurstAndRefill(t *testing.T) {
	l, now := newTestLimiter()
	user := uuid.NewV4()

	for range 3 {
		assert.Zero(t, l.Wait(user))
	}
	assert.Equal(t, time.Second, l.Wait(user))

	assert.Equal(t, time.Second, l.Wait(user))

	*now = now.Add(time.Second)
	assert.Zero(t, l.Wait(user))
	assert.Equal(t, time.Second, l.Wait(user))

	*now = now.Add(10 * time.Second)
	for range 3 {
		assert.Zero(t, l.Wait(user))
	}
}

func TestWaitSeparateUsers(t *testing.T) {
	l, _ := newTestLimiter()
	first, second := uuid.NewV4(), uuid.NewV4()

	for range 3 {
		assert.Zero(t, l.Wait(first))
	}
	assert.Positive(t, l.Wait(first))
	assert.Zero(t, l.Wait(second))
}

func TestSweepForgetsIdleUsers(t *testing.T) {
	l, now := newTestLimiter()
	idle, active := uuid.NewV4(), uuid.NewV4()

	l.Wait(idle)
	*now = now.Add(5 * time.Minute)
	l.Wait(active)
	assert.Len(t, l.users, 2)

	*now = now.Add(6 * time.Minute)
	l.Wait(active)
	assert.Len(t, l.users, 1)
	assert.Contains(t, l.users, active)
}
