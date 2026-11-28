package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupMapperGrokForbiddenReplayAdminOnly(t *testing.T) {
	policy := domain.DefaultGrokForbiddenReplayConfig()
	source := &service.Group{ID: 52, Platform: service.PlatformGrok, GrokForbiddenReplayConfig: &policy}
	admin := GroupFromServiceAdmin(source)
	raw, err := json.Marshal(admin)
	require.NoError(t, err)
	require.Contains(t, string(raw), "grok_forbidden_replay_config")
	require.Equal(t, source.GrokForbiddenReplayConfig, admin.GrokForbiddenReplayConfig)
	admin.GrokForbiddenReplayConfig.Rules[0].Threshold = 10
	require.Equal(t, 1, source.GrokForbiddenReplayConfig.Rules[0].Threshold)
	raw, err = json.Marshal(GroupFromService(source))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "grok_forbidden_replay_config")
}
