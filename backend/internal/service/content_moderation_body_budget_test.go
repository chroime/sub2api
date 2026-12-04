package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/stretchr/testify/require"
)

// Construct without workers so admission, request release and worker ownership
// can be observed independently, without timing the allocator or the network.
func newModerationBodyBudgetService(t *testing.T, record bool, endpoint string) (*ContentModerationService, *contentModerationTestRepo) {
	t.Helper()
	cfg := defaultContentModerationConfig()
	cfg.Enabled, cfg.AllGroups, cfg.WorkerCount, cfg.QueueSize = true, true, 1, 1
	cfg.Mode, cfg.APIKeys, cfg.BaseURL = ContentModerationModeObserve, []string{"test-key"}, endpoint
	if record {
		cfg.Mode = ContentModerationModePreBlock
		cfg.KeywordBlockingMode = ContentModerationKeywordModeKeywordOnly
		cfg.BlockedKeywords = []string{"blocked"}
	}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	svc := NewContentModerationService(nil, nil, nil, nil, nil, nil, nil, nil)
	svc.settingRepo = &contentModerationTestSettingRepo{values: map[string]string{
		SettingKeyRiskControlEnabled: "true", SettingKeyContentModerationConfig: string(raw),
	}}
	repo := &contentModerationTestRepo{}
	svc.repo = repo
	t.Cleanup(svc.Stop)
	return svc, repo
}

func moderationBodyBudgetInput() ContentModerationCheckInput {
	return ContentModerationCheckInput{
		Protocol:    ContentModerationProtocolOpenAIImages,
		Body:        []byte(`{"prompt":"blocked"}`),
		RequestBody: []byte(`{"prompt":"blocked","extension":"original request"}`),
	}
}

func TestContentModerationBodyBudgetRejectsUnfundedAsyncRetention(t *testing.T) {
	for _, record := range []bool{false, true} {
		t.Run(map[bool]string{false: "observe", true: "record"}[record], func(t *testing.T) {
			svc, _ := newModerationBodyBudgetService(t, record, "http://unused.invalid")
			input := moderationBodyBudgetInput()
			limit := int64(len(input.RequestBody))
			budget := pkghttputil.NewBodyMemoryBudget(limit)
			ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			defer release()
			require.NoError(t, pkghttputil.ReserveRequestBodyMemory(ctx, limit))
			_, err := svc.Check(ctx, input)
			require.NoError(t, err)
			require.Zero(t, len(svc.asyncQueueOf()), "an exhausted request budget must not retain another full request")
			require.EqualValues(t, 1, svc.asyncDropped.Load())
			require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(ctx, 1), pkghttputil.ErrRequestBodyMemoryBudget, "dropping a copy must not refund the source body")
		})
	}
}

func TestContentModerationBodyBudgetRetainedUntilStop(t *testing.T) {
	for _, record := range []bool{false, true} {
		t.Run(map[bool]string{false: "observe", true: "record"}[record], func(t *testing.T) {
			svc, _ := newModerationBodyBudgetService(t, record, "http://unused.invalid")
			input := moderationBodyBudgetInput()
			const limit = int64(4096)
			budget := pkghttputil.NewBodyMemoryBudget(limit)
			ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			t.Cleanup(release)
			require.NoError(t, pkghttputil.ReserveRequestBodyMemory(ctx, int64(len(input.RequestBody))))
			_, err := svc.Check(ctx, input)
			require.NoError(t, err)
			require.Len(t, svc.asyncQueueOf(), 1)
			release()
			probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			defer releaseProbe()
			require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(probe, limit), pkghttputil.ErrRequestBodyMemoryBudget, "queued evidence must stay charged after the handler returns")
			svc.Stop()
			require.Empty(t, svc.asyncQueueOf())
			require.NoError(t, pkghttputil.ReserveRequestBodyMemory(probe, limit), "Stop must release pending evidence reservations")
			svc.Stop()
		})
	}
}

func TestContentModerationBodyBudgetCopyIsAdditionalToIngress(t *testing.T) {
	svc, _ := newModerationBodyBudgetService(t, false, "http://unused.invalid")
	input := moderationBodyBudgetInput()
	sourceBytes := int64(len(input.RequestBody))
	copyBytes := int64(len(input.Body) + len(input.RequestBody))
	budget := pkghttputil.NewBodyMemoryBudget(sourceBytes + copyBytes)
	ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer release()
	require.NoError(t, pkghttputil.ReserveRequestBodyMemory(ctx, sourceBytes))
	_, err := svc.Check(ctx, input)
	require.NoError(t, err)
	require.Len(t, svc.asyncQueueOf(), 1)
	probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer releaseProbe()
	require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(probe, 1), pkghttputil.ErrRequestBodyMemoryBudget, "cloning must charge both live buffers, not transfer the source reservation")
	svc.Stop()
	require.NoError(t, pkghttputil.ReserveRequestBodyMemory(probe, copyBytes))
	require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(probe, 1), pkghttputil.ErrRequestBodyMemoryBudget, "releasing the copy must leave the handler's source charged")
}

func TestContentModerationBodyBudgetWorkerSkipReleases(t *testing.T) {
	svc, _ := newModerationBodyBudgetService(t, false, "http://unused.invalid")
	input := moderationBodyBudgetInput()
	const limit = int64(4096)
	budget := pkghttputil.NewBodyMemoryBudget(limit)
	ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	_, err := svc.Check(ctx, input)
	require.NoError(t, err)
	release()
	snapshot, err := svc.loadRuntimeSnapshot(context.Background())
	require.NoError(t, err)
	disabled := *snapshot
	config := *snapshot.config
	config.Enabled = false
	disabled.config = &config
	svc.runtimeSnapshot.Store(&disabled)
	svc.workers.Add(1)
	go func() { defer svc.workers.Done(); svc.worker(0) }()
	probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer releaseProbe()
	require.Eventually(t, func() bool { return pkghttputil.ReserveRequestBodyMemory(probe, limit) == nil }, time.Second, time.Millisecond, "a task skipped after a config change must release its reservation")
	require.Zero(t, svc.asyncProcessed.Load())
}

func TestContentModerationBodyBudgetQueueDropDoesNotLeak(t *testing.T) {
	svc, _ := newModerationBodyBudgetService(t, false, "http://unused.invalid")
	input := moderationBodyBudgetInput()
	copyBytes := int64(len(input.Body) + len(input.RequestBody))
	budget := pkghttputil.NewBodyMemoryBudget(copyBytes * 2)
	ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer release()
	for range 2 {
		_, err := svc.Check(ctx, input)
		require.NoError(t, err)
	}
	require.Len(t, svc.asyncQueueOf(), 1)
	require.EqualValues(t, 1, svc.asyncDropped.Load())
	probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer releaseProbe()
	require.NoError(t, pkghttputil.ReserveRequestBodyMemory(probe, copyBytes), "the dropped task must release its copy")
	require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(probe, 1), pkghttputil.ErrRequestBodyMemoryBudget, "the accepted task must remain charged")
	svc.Stop()
	require.NoError(t, pkghttputil.ReserveRequestBodyMemory(probe, copyBytes))
	_, err := svc.Check(ctx, input)
	require.NoError(t, err)
	require.Empty(t, svc.asyncQueueOf(), "admission after Stop must not strand a new lease")
}

func TestContentModerationBodyBudgetWorkerReleasesAndPreservesSnapshot(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"category_scores":{"sexual":1}}]}`))
	}))
	defer upstream.Close()
	for _, record := range []bool{false, true} {
		t.Run(map[bool]string{false: "observe", true: "record"}[record], func(t *testing.T) {
			svc, repo := newModerationBodyBudgetService(t, record, upstream.URL)
			input := moderationBodyBudgetInput()
			const limit = int64(4096)
			budget := pkghttputil.NewBodyMemoryBudget(limit)
			ctx, release := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			_, err := svc.Check(ctx, input)
			require.NoError(t, err)
			require.Len(t, svc.asyncQueueOf(), 1)
			clear(input.Body)
			clear(input.RequestBody)
			release()
			svc.workers.Add(1)
			go func() { defer svc.workers.Done(); svc.worker(0) }()
			require.Eventually(t, func() bool { return svc.asyncProcessed.Load() == 1 }, time.Second*3, time.Millisecond)
			logs := repo.snapshotLogs()
			require.Len(t, logs, 1)
			require.NotNil(t, logs[0].InputContent)
			require.Contains(t, *logs[0].InputContent, "original request")
			probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			defer releaseProbe()
			require.Eventually(t, func() bool { return pkghttputil.ReserveRequestBodyMemory(probe, limit) == nil }, time.Second, time.Millisecond, "worker completion must release its lease")
		})
	}
}
