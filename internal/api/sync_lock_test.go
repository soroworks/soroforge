package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/api"
	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serializingService instruments Deploy, Upgrade, and Track so tests can gate
// execution with channels and assert whether operations overlap.
type serializingService struct {
	*fakeService

	mu      sync.Mutex
	active  int
	maxSeen int
	panicOn bool
	retErr  error

	started chan string
	release chan struct{}
}

func newSerializingService() *serializingService {
	return &serializingService{
		fakeService: &fakeService{
			deployResult:  &deploy.DeployResult{Alias: "counter", Network: "testnet", ContractID: "CCOUNTER"},
			upgradeResult: &deploy.UpgradeResult{Alias: "counter", Network: "testnet", WasmHash: "new"},
		},
		started: make(chan string, 16),
		release: make(chan struct{}, 16),
	}
}

func (s *serializingService) enter(ctx context.Context, alias string) error {
	s.mu.Lock()
	shouldPanic := s.panicOn
	s.panicOn = false
	retErr := s.retErr
	s.retErr = nil
	s.active++
	if s.active > s.maxSeen {
		s.maxSeen = s.active
	}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}()

	if shouldPanic {
		panic("boom in service")
	}

	s.started <- alias

	select {
	case <-s.release:
	case <-ctx.Done():
		return ctx.Err()
	}

	return retErr
}

func (s *serializingService) Deploy(ctx context.Context, req deploy.DeployRequest) (*deploy.DeployResult, error) {
	if err := s.enter(ctx, req.Alias); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fakeService.Deploy(ctx, req)
}

func (s *serializingService) Upgrade(ctx context.Context, req deploy.UpgradeRequest) (*deploy.UpgradeResult, error) {
	if err := s.enter(ctx, req.Alias); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fakeService.Upgrade(ctx, req)
}

func (s *serializingService) Track(ctx context.Context, req deploy.TrackRequest) (*deploy.TrackResult, error) {
	if err := s.enter(ctx, req.Alias); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fakeService.Track(ctx, req)
}

func (s *serializingService) maxConcurrent() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxSeen
}

func (s *serializingService) totalCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func doWithContext(t *testing.T, ctx context.Context, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	encoded, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(encoded))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testToken)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestSyncUpgradesOnSameAliasAreSerialized(t *testing.T) {
	svc := newSerializingService()
	router := newTestRouter(t, svc)

	res1 := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		res1 <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
	}()

	select {
	case alias := <-svc.started:
		assert.Equal(t, "counter", alias)
	case <-time.After(5 * time.Second):
		t.Fatal("first sync upgrade never reached service")
	}

	res2 := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		res2 <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
	}()

	// While the first upgrade holds the alias, the second must wait rather
	// than entering the service concurrently.
	select {
	case <-svc.started:
		t.Fatal("second sync upgrade ran concurrently with first")
	case <-time.After(75 * time.Millisecond):
	}

	svc.release <- struct{}{}
	require.Equal(t, http.StatusOK, (<-res1).Code)

	select {
	case alias := <-svc.started:
		assert.Equal(t, "counter", alias)
	case <-time.After(5 * time.Second):
		t.Fatal("second sync upgrade never entered service after first released")
	}

	svc.release <- struct{}{}
	require.Equal(t, http.StatusOK, (<-res2).Code)
	assert.Equal(t, 1, svc.maxConcurrent())
	assert.Equal(t, 2, svc.totalCalls())
}

func TestSyncDeployAndTrackOnSameAliasAreSerializedWithUpgrade(t *testing.T) {
	svc := newSerializingService()
	router := newTestRouter(t, svc)

	deployRes := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		deployRes <- do(t, router, http.MethodPost, "/v1/deploy", map[string]any{"alias": "counter"}, nil)
	}()

	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("sync deploy never reached service")
	}

	trackRes := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		trackRes <- do(t, router, http.MethodPost, "/v1/track",
			map[string]any{"alias": "counter", "contract_id": "CCOUNTER"}, nil)
	}()

	select {
	case <-svc.started:
		t.Fatal("sync track ran concurrently with sync deploy on the same alias")
	case <-time.After(75 * time.Millisecond):
	}

	svc.release <- struct{}{}
	require.Equal(t, http.StatusCreated, (<-deployRes).Code)

	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("sync track never ran after sync deploy released")
	}

	svc.release <- struct{}{}
	require.Equal(t, http.StatusCreated, (<-trackRes).Code)
	assert.Equal(t, 1, svc.maxConcurrent())
}

func TestSyncAndAsyncOnSameAliasAreSerializedBothOrders(t *testing.T) {
	t.Run("sync then async", func(t *testing.T) {
		svc := newSerializingService()
		router := newTestRouter(t, svc)

		syncRes := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			syncRes <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		}()

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("sync upgrade never reached service")
		}

		job := submitAsync(t, router, "/v1/upgrade", map[string]any{"alias": "counter"})

		select {
		case <-svc.started:
			t.Fatal("async job ran concurrently with in-flight sync operation")
		case <-time.After(75 * time.Millisecond):
		}

		queued := do(t, router, http.MethodGet, "/v1/jobs/"+job.ID, nil, nil)
		require.Equal(t, http.StatusOK, queued.Code)
		var qb jobBody
		require.NoError(t, json.Unmarshal(queued.Body.Bytes(), &qb))
		assert.Equal(t, api.JobQueued, qb.State)

		svc.release <- struct{}{}
		require.Equal(t, http.StatusOK, (<-syncRes).Code)

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("queued async job never started after sync finished")
		}

		svc.release <- struct{}{}
		assert.Equal(t, api.JobSucceeded, waitForJob(t, router, job.ID).State)
		assert.Equal(t, 1, svc.maxConcurrent())
	})

	t.Run("async then sync", func(t *testing.T) {
		svc := newSerializingService()
		router := newTestRouter(t, svc)

		job := submitAsync(t, router, "/v1/deploy", map[string]any{"alias": "counter"})

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("async deploy never reached service")
		}

		syncRes := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			syncRes <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		}()

		select {
		case <-svc.started:
			t.Fatal("sync upgrade ran concurrently with in-flight async job")
		case <-time.After(75 * time.Millisecond):
		}

		svc.release <- struct{}{}
		assert.Equal(t, api.JobSucceeded, waitForJob(t, router, job.ID).State)

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("sync upgrade never ran after async job finished")
		}

		svc.release <- struct{}{}
		require.Equal(t, http.StatusOK, (<-syncRes).Code)
		assert.Equal(t, 1, svc.maxConcurrent())
	})
}

func TestSyncOperationsOnDifferentAliasesRunInParallel(t *testing.T) {
	svc := newSerializingService()
	router := newTestRouter(t, svc)

	resA := make(chan *httptest.ResponseRecorder, 1)
	resB := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		resA <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "alpha"}, nil)
	}()
	go func() {
		resB <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "beta"}, nil)
	}()

	// Both must enter the service BEFORE either is released, proving different
	// aliases do not block one another.
	seen := map[string]bool{}
	for range 2 {
		select {
		case alias := <-svc.started:
			seen[alias] = true
		case <-time.After(5 * time.Second):
			t.Fatalf("different aliases blocked each other; only saw %v", seen)
		}
	}
	assert.True(t, seen["alpha"])
	assert.True(t, seen["beta"])
	assert.Equal(t, 2, svc.maxConcurrent())

	svc.release <- struct{}{}
	svc.release <- struct{}{}
	assert.Equal(t, http.StatusOK, (<-resA).Code)
	assert.Equal(t, http.StatusOK, (<-resB).Code)
}

func TestSyncAliasLockReleasedOnErrorPanicAndCancellation(t *testing.T) {
	t.Run("released after error", func(t *testing.T) {
		svc := newSerializingService()
		svc.retErr = errors.New("simulateTransaction: connection refused")
		router := newTestRouter(t, svc)

		svc.release <- struct{}{}
		first := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusInternalServerError, first.Code)
		<-svc.started

		// Lock must be free for the next request on the same alias.
		svc.release <- struct{}{}
		second := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusOK, second.Code)
		<-svc.started
	})

	t.Run("released after panic recovered by middleware", func(t *testing.T) {
		svc := newSerializingService()
		svc.panicOn = true
		router, err := api.NewRouter(api.Options{
			Service:   svc,
			Tokens:    testTokens(),
			Readiness: healthyReadiness{},
			Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		require.NoError(t, err)

		first := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusInternalServerError, first.Code)

		// Lock must have been released via defer before Recoverer finished.
		svc.release <- struct{}{}
		second := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusOK, second.Code)
		<-svc.started
	})

	t.Run("released when holder context is canceled", func(t *testing.T) {
		svc := newSerializingService()
		router := newTestRouter(t, svc)

		ctx, cancel := context.WithCancel(context.Background())
		firstRes := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			firstRes <- doWithContext(t, ctx, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"})
		}()

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("first upgrade never reached service")
		}

		cancel()
		assert.Equal(t, http.StatusInternalServerError, (<-firstRes).Code)

		svc.release <- struct{}{}
		second := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusOK, second.Code)
		<-svc.started
	})

	t.Run("canceled waiter does not hold or poison lock", func(t *testing.T) {
		svc := newSerializingService()
		router := newTestRouter(t, svc)

		holderRes := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			holderRes <- do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		}()

		select {
		case <-svc.started:
		case <-time.After(5 * time.Second):
			t.Fatal("holder upgrade never reached service")
		}

		waiterCtx, cancelWaiter := context.WithCancel(context.Background())
		waiterRes := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			waiterRes <- doWithContext(t, waiterCtx, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"})
		}()

		// Cancel the waiting request while the holder still holds the alias lock.
		cancelWaiter()
		rec := <-waiterRes
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		// Release the holder; the waiter must not have entered the service.
		svc.release <- struct{}{}
		require.Equal(t, http.StatusOK, (<-holderRes).Code)
		assert.Equal(t, 1, svc.totalCalls())

		// A subsequent request on the same alias must acquire the lock cleanly.
		svc.release <- struct{}{}
		next := do(t, router, http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}, nil)
		assert.Equal(t, http.StatusOK, next.Code)
		<-svc.started
		assert.Equal(t, 2, svc.totalCalls())
	})
}
