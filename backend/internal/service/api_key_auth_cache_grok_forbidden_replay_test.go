//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotGrokForbiddenReplayRoundTripAndIsolation(t *testing.T) {
	config := domain.DefaultGrokForbiddenReplayConfig()
	config.Enabled = false
	config.Revision = "generation-one"
	config.Rules[0].Keywords = []string{"busy"}
	key := &APIKey{ID: 1, User: &User{ID: 1, Status: StatusActive}, Group: &Group{ID: 52, Platform: PlatformGrok, GrokForbiddenReplayConfig: &config}}
	svc := &APIKeyService{}
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	key.Group.GrokForbiddenReplayConfig.Rules[0].Keywords[0] = "modified"
	require.Equal(t, "busy", snapshot.Group.GrokForbiddenReplayConfig.Rules[0].Keywords[0])
	bytes, err := json.Marshal(snapshot)
	require.NoError(t, err)
	var decoded APIKeyAuthSnapshot
	require.NoError(t, json.Unmarshal(bytes, &decoded))
	restored := svc.snapshotToAPIKey("fixture-key", &decoded)
	require.Equal(t, snapshot.Group.GrokForbiddenReplayConfig, restored.Group.GrokForbiddenReplayConfig)
	restored.Group.GrokForbiddenReplayConfig.Rules[0].Keywords[0] = "modified-again"
	require.Equal(t, "busy", decoded.Group.GrokForbiddenReplayConfig.Rules[0].Keywords[0])
	snapshot.Version = 34
	_, used, err := svc.applyAuthCacheEntry("fixture-key", &APIKeyAuthCacheEntry{Snapshot: snapshot})
	require.NoError(t, err)
	require.False(t, used, "old cached group policy must reload from repository")
}
