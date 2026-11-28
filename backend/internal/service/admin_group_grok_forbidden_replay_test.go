//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAdminGroupGrokForbiddenReplayCreateUpdateAndGeneration(t *testing.T) {
	ctx := context.Background()
	policy := domain.DefaultGrokForbiddenReplayConfig()
	policy.Revision = "untrusted-client"
	repo := &groupRepoStubForAdmin{createID: 52, getByIDByID: map[int64]*Group{}}
	invalidator := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
	created, err := svc.CreateGroup(ctx, &CreateGroupInput{Name: "Grok", Platform: PlatformGrok, RateMultiplier: 1, GrokForbiddenReplayConfig: &policy})
	require.NoError(t, err)
	require.NotNil(t, created.GrokForbiddenReplayConfig)
	first := created.GrokForbiddenReplayConfig.Revision
	require.NotEmpty(t, first)
	require.NotEqual(t, "untrusted-client", first)
	policy.Rules[0].Threshold = 99
	require.Equal(t, 1, created.GrokForbiddenReplayConfig.Rules[0].Threshold)
	repo.getByIDByID[52] = created
	preserved, err := svc.UpdateGroup(ctx, 52, &UpdateGroupInput{Name: "renamed"})
	require.NoError(t, err)
	require.Equal(t, first, preserved.GrokForbiddenReplayConfig.Revision)
	unchanged := domain.CloneGrokForbiddenReplayConfig(preserved.GrokForbiddenReplayConfig)
	unchanged.Revision = "override"
	same, err := svc.UpdateGroup(ctx, 52, &UpdateGroupInput{GrokForbiddenReplayConfig: unchanged})
	require.NoError(t, err)
	require.Equal(t, first, same.GrokForbiddenReplayConfig.Revision)
	disabled := domain.CloneGrokForbiddenReplayConfig(same.GrokForbiddenReplayConfig)
	disabled.Enabled = false
	off, err := svc.UpdateGroup(ctx, 52, &UpdateGroupInput{GrokForbiddenReplayConfig: disabled})
	require.NoError(t, err)
	second := off.GrokForbiddenReplayConfig.Revision
	require.NotEqual(t, first, second)
	require.False(t, off.GrokForbiddenReplayConfig.Enabled)
	enabled := domain.CloneGrokForbiddenReplayConfig(off.GrokForbiddenReplayConfig)
	enabled.Enabled = true
	on, err := svc.UpdateGroup(ctx, 52, &UpdateGroupInput{GrokForbiddenReplayConfig: enabled})
	require.NoError(t, err)
	require.NotEqual(t, first, on.GrokForbiddenReplayConfig.Revision)
	require.NotEqual(t, second, on.GrokForbiddenReplayConfig.Revision)
	require.Len(t, invalidator.groupIDs, 4)
	clone := cloneGroupForDuplicate(on, "operation")
	require.NotEqual(t, on.GrokForbiddenReplayConfig.Revision, clone.GrokForbiddenReplayConfig.Revision)
	clone.GrokForbiddenReplayConfig.Rules[0].Threshold = 5
	require.Equal(t, 1, on.GrokForbiddenReplayConfig.Rules[0].Threshold)
}

func TestAdminGroupGrokForbiddenReplayLegacyValidationAndSimpleMode(t *testing.T) {
	for _, simple := range []bool{false, true} {
		repo := &groupRepoStubForAdmin{}
		svc := &adminServiceImpl{groupRepo: repo}
		if simple {
			svc.cfg = &config.Config{RunMode: config.RunModeSimple}
		}
		legacy, err := svc.CreateGroup(context.Background(), &CreateGroupInput{Name: "Grok", Platform: PlatformGrok, RateMultiplier: 1})
		require.NoError(t, err)
		require.Nil(t, legacy.GrokForbiddenReplayConfig)
		policy := domain.DefaultGrokForbiddenReplayConfig()
		policy.Enabled = false
		group, err := svc.CreateGroup(context.Background(), &CreateGroupInput{Name: "Grok", Platform: PlatformGrok, RateMultiplier: 1, GrokForbiddenReplayConfig: &policy})
		require.NoError(t, err)
		require.NotNil(t, group.GrokForbiddenReplayConfig)
		require.False(t, group.GrokForbiddenReplayConfig.Enabled)
	}
	for _, platform := range []string{PlatformOpenAI, PlatformGrok} {
		repo := &groupRepoStubForAdmin{}
		svc := &adminServiceImpl{groupRepo: repo}
		policy := domain.DefaultGrokForbiddenReplayConfig()
		policy.Rules[0].CooldownSeconds = 0
		_, err := svc.CreateGroup(context.Background(), &CreateGroupInput{Name: "bad", Platform: platform, RateMultiplier: 1, GrokForbiddenReplayConfig: &policy})
		require.Error(t, err)
		require.Nil(t, repo.created)
	}
}
