package api

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeyedMutexCanceledWaiterDoesNotHoldOrPoisonLock(t *testing.T) {
	m := newKeyedMutex()

	rel1, err := m.acquireContext(context.Background(), "counter")
	require.NoError(t, err)

	ctx2, cancel2 := context.WithCancel(context.Background())
	waiterDone := make(chan error, 1)
	go func() {
		rel2, err := m.acquireContext(ctx2, "counter")
		if rel2 != nil {
			rel2()
		}
		waiterDone <- err
	}()

	// Wait deterministically until the waiter is registered on the lock.
	require.Eventually(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		lock, ok := m.locks["counter"]
		return ok && lock.waiters == 2
	}, time.Second, time.Millisecond)

	cancel2()
	require.ErrorIs(t, <-waiterDone, context.Canceled)

	m.mu.Lock()
	lock, ok := m.locks["counter"]
	require.True(t, ok)
	assert.Equal(t, 1, lock.waiters)
	m.mu.Unlock()

	rel1()

	m.mu.Lock()
	assert.Empty(t, m.locks, "lock map must not leak entries after holder and canceled waiter exit")
	m.mu.Unlock()

	// The lock must remain acquirable after a canceled waiter.
	rel3, err := m.acquireContext(context.Background(), "counter")
	require.NoError(t, err)
	rel3()

	m.mu.Lock()
	assert.Empty(t, m.locks)
	m.mu.Unlock()
}

func TestKeyedMutexPreCanceledContextDoesNotAcquireOrLeak(t *testing.T) {
	m := newKeyedMutex()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rel, err := m.acquireContext(ctx, "counter")
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, rel)

	m.mu.Lock()
	assert.Empty(t, m.locks)
	m.mu.Unlock()
}

func TestKeyedMutexConcurrentWaitersAndCancellations(t *testing.T) {
	m := newKeyedMutex()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			if i%3 == 0 {
				cancel()
			}
			rel, err := m.acquireContext(ctx, "shared")
			if err == nil {
				rel()
			}
		}(i)
	}
	wg.Wait()

	m.mu.Lock()
	assert.Empty(t, m.locks)
	m.mu.Unlock()
}
