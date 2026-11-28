package service

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func configuredReplayGuard(store *grokForbiddenReplayStore, config *domain.GrokForbiddenReplayConfig, key, group int64, body string) *GrokForbiddenReplayGuard {
	return newGrokForbiddenReplayGuardWithConfigAndStore(store, key, group, "/v1/responses", []byte(body), config)
}

func finishReplay403(guard *GrokForbiddenReplayGuard, now time.Time, body string) bool {
	ctx := WithGrokForbiddenReplayGuard(context.Background(), guard)
	recordGrokForbiddenReplayUpstreamStatus(ctx, http.StatusForbidden, []byte(body))
	return guard.Finish(false, now)
}

func TestGrokForbiddenReplayConfiguredDisabledAndRevisionIsolation(t *testing.T) {
	now := time.Now()
	store := newGrokForbiddenReplayStore()
	config := domain.DefaultGrokForbiddenReplayConfig()
	config.Revision = "one"
	require.True(t, finishReplay403(configuredReplayGuard(store, &config, 1, 52, `{"model":"grok"}`), now, ""))
	disabled := domain.CloneGrokForbiddenReplayConfig(&config)
	disabled.Enabled = false
	guard := configuredReplayGuard(store, disabled, 1, 52, `{"model":"grok"}`)
	_, _, blocked := guard.Blocked(now)
	require.False(t, blocked)
	require.False(t, finishReplay403(guard, now, ""))
	for _, tc := range []struct {
		key, group int64
		revision   string
	}{{2, 52, "one"}, {1, 53, "one"}, {1, 52, "two"}} {
		updated := domain.CloneGrokForbiddenReplayConfig(&config)
		updated.Revision = tc.revision
		_, _, blocked = configuredReplayGuard(store, updated, tc.key, tc.group, `{"model":"grok"}`).Blocked(now)
		require.False(t, blocked)
	}
	_, _, blocked = configuredReplayGuard(store, &config, 1, 52, `{"model":"grok"}`).Blocked(now)
	require.True(t, blocked)
}

func TestGrokForbiddenReplayConfiguredThresholdWindowAndCooldown(t *testing.T) {
	now := time.Now()
	store := newGrokForbiddenReplayStore()
	config := domain.DefaultGrokForbiddenReplayConfig()
	config.Rules[0].Threshold = 2
	config.Rules[0].WindowSeconds = 10
	config.Rules[0].CooldownSeconds = 5
	makeGuard := func() *GrokForbiddenReplayGuard { return configuredReplayGuard(store, &config, 1, 52, "same") }
	require.True(t, finishReplay403(makeGuard(), now, ""))
	_, _, blocked := makeGuard().Blocked(now.Add(time.Second))
	require.False(t, blocked)
	// The first event falls outside the half-open ten-second window.
	require.True(t, finishReplay403(makeGuard(), now.Add(10*time.Second), ""))
	_, _, blocked = makeGuard().Blocked(now.Add(10 * time.Second))
	require.False(t, blocked)
	require.True(t, finishReplay403(makeGuard(), now.Add(11*time.Second), ""))
	wait, _, blocked := makeGuard().Blocked(now.Add(12 * time.Second))
	require.True(t, blocked)
	require.Equal(t, 4*time.Second, wait)
	// Late completions from concurrent requests must not extend the active block.
	require.False(t, finishReplay403(makeGuard(), now.Add(14*time.Second), ""))
	_, _, blocked = makeGuard().Blocked(now.Add(16 * time.Second))
	require.False(t, blocked)
	require.True(t, finishReplay403(makeGuard(), now.Add(16*time.Second), ""))
	_, _, blocked = makeGuard().Blocked(now.Add(16 * time.Second))
	require.False(t, blocked, "cooldown starts a fresh count")
}

func TestGrokForbiddenReplayConfiguredErrorMatching(t *testing.T) {
	for _, tc := range []struct {
		name, mode, body string
		keywords         []string
		matches          bool
	}{
		{"any", "all", `{"error":"denied"}`, nil, true},
		{"content", "content_policy", `{"error":{"code":"content_policy_violation","message":"blocked"}}`, nil, true},
		{"wrapped content", "content_policy", `{"response":{"error":{"code":"content_policy_violation","message":"blocked"}}}`, nil, true},
		{"content category", "content_policy", `{"error":{"category":"content_policy_violation"}}`, nil, true},
		{"access is not content", "content_policy", `{"error":{"code":"account_suspended","message":"account suspended"}}`, nil, false},
		{"keyword code", "keywords", `{"error":{"code":"quota_denied"}}`, []string{"QUOTA"}, true},
		{"wrapped keyword code", "keywords", `{"response":{"error":{"code":"quota_denied"}}}`, []string{"QUOTA"}, true},
		{"keyword message", "keywords", `{"error":{"message":"Request is Busy"}}`, []string{"busy", "quota"}, true},
		{"not request echo", "keywords", `{"error":{"message":"busy"},"input":"quota"}`, []string{"quota"}, false},
		{"not malformed request echo", "keywords", `{"error":{"message":"busy"},"input":"quota"`, []string{"quota"}, false},
		{"not content in request echo", "content_policy", `{"error":{"message":"busy"},"input":"request blocked by policy"}`, nil, false},
		{"not response text echo", "keywords", `{"error":{"message":"busy"},"response":"quota"}`, []string{"quota"}, false},
		{"not response content echo", "content_policy", `{"error":{"message":"busy"},"response":"request blocked by policy"}`, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newGrokForbiddenReplayStore()
			config := domain.DefaultGrokForbiddenReplayConfig()
			config.Rules[0].ErrorMatch = tc.mode
			config.Rules[0].Keywords = tc.keywords
			now := time.Now()
			guard := configuredReplayGuard(store, &config, 1, 52, "same")
			require.Equal(t, tc.matches, finishReplay403(guard, now, tc.body))
			_, _, blocked := configuredReplayGuard(store, &config, 1, 52, "same").Blocked(now)
			require.Equal(t, tc.matches, blocked)
		})
	}
}

func TestGrokForbiddenReplayConfiguredJSONMatching(t *testing.T) {
	for _, tc := range []struct {
		name, first, replay string
		matches             bool
	}{
		{"order whitespace", `{"model":"grok","input":[{"a":1,"b":2}]}`, `{ "input": [{"b":2,"a":1}], "model":"grok" }`, true},
		{"number precision", `{"n":9007199254740992}`, `{"n":9007199254740993}`, false},
		{"numeric spelling", `{"n":1}`, `{"n":1.0}`, false},
		{"array order", `{"n":[1,2]}`, `{"n":[2,1]}`, false},
		{"tools retained", `{"input":"x","tools":[1]}`, `{"input":"x","tools":[2]}`, false},
		{"duplicate keys fallback", `{"a":1,"a":2}`, `{"a":2}`, false},
		{"invalid fallback", `{"a":1`, `{"a":1`, true},
		{"surrogate fallback", `{"a":"\ud800"}`, `{"a":"\ufffd"}`, false},
		{"valid replacement character", `{"a":"\ufffd","b":1}`, `{"b":1, "a":"\ufffd"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			store := newGrokForbiddenReplayStore()
			config := domain.DefaultGrokForbiddenReplayConfig()
			config.Rules[0].RequestMatch = "json"
			require.True(t, finishReplay403(configuredReplayGuard(store, &config, 1, 52, tc.first), now, ""))
			_, _, blocked := configuredReplayGuard(store, &config, 1, 52, tc.replay).Blocked(now)
			require.Equal(t, tc.matches, blocked)
		})
	}
}

func TestGrokForbiddenReplayConfiguredMultipleRulesAndStatusReset(t *testing.T) {
	now := time.Now()
	store := newGrokForbiddenReplayStore()
	config := domain.DefaultGrokForbiddenReplayConfig()
	second := config.Rules[0]
	second.ID = "second"
	second.CooldownSeconds = 120
	config.Rules = append(config.Rules, second)
	require.True(t, finishReplay403(configuredReplayGuard(store, &config, 1, 52, "same"), now, ""))
	wait, _, blocked := configuredReplayGuard(store, &config, 1, 52, "same").Blocked(now.Add(time.Second))
	require.True(t, blocked)
	require.Equal(t, 119*time.Second, wait)
	guard := configuredReplayGuard(store, &config, 1, 52, "recovered")
	ctx := WithGrokForbiddenReplayGuard(context.Background(), guard)
	recordGrokForbiddenReplayUpstreamStatus(ctx, 403, []byte(`{"error":"denied"}`))
	recordGrokForbiddenReplayUpstreamStatus(ctx, 200)
	require.False(t, guard.Finish(false, now))
}

func TestGrokForbiddenReplayConfiguredConcurrentAndCapacity(t *testing.T) {
	now := time.Now()
	store := newGrokForbiddenReplayStore()
	config := domain.DefaultGrokForbiddenReplayConfig()
	config.Rules[0].Threshold = 100
	var workers sync.WaitGroup
	for range 100 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			finishReplay403(configuredReplayGuard(store, &config, 1, 52, "same"), now, "")
		}()
	}
	workers.Wait()
	_, _, blocked := configuredReplayGuard(store, &config, 1, 52, "same").Blocked(now)
	require.True(t, blocked)
	store = newGrokForbiddenReplayStore()
	store.maxEntries = 2
	config.Rules[0].Threshold = 1
	for i := range 3 {
		require.True(t, finishReplay403(configuredReplayGuard(store, &config, 1, 52, fmt.Sprint(i)), now, ""))
	}
	_, _, blocked = configuredReplayGuard(store, &config, 1, 52, "0").Blocked(now)
	require.False(t, blocked)
	_, _, blocked = configuredReplayGuard(store, &config, 1, 52, "2").Blocked(now)
	require.True(t, blocked)
}
