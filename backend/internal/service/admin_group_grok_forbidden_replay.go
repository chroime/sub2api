package service

import (
	"reflect"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

// Omission preserves existing configuration; only a semantic policy change
// rotates the generation. A caller cannot choose or restore a generation.
func normalizeGroupGrokForbiddenReplayConfig(platform string, incoming, previous *GrokForbiddenReplayConfig) (*GrokForbiddenReplayConfig, error) {
	if platform != PlatformGrok {
		if incoming != nil {
			return nil, infraerrors.BadRequest("INVALID_GROK_FORBIDDEN_REPLAY_CONFIG", "403 replay protection is configurable only for Grok groups")
		}
		return nil, nil
	}
	if incoming == nil {
		return domain.CloneGrokForbiddenReplayConfig(previous), nil
	}
	policy, err := domain.NormalizeGrokForbiddenReplayConfig(incoming)
	if err != nil {
		return nil, infraerrors.BadRequest("INVALID_GROK_FORBIDDEN_REPLAY_CONFIG", err.Error())
	}
	policy.Revision = ""
	old := domain.CloneGrokForbiddenReplayConfig(previous)
	if old != nil {
		revision := old.Revision
		old.Revision = ""
		if reflect.DeepEqual(old, policy) && revision != "" {
			policy.Revision = revision
			return policy, nil
		}
	}
	policy.Revision = uuid.NewString()
	return policy, nil
}

func cloneGrokForbiddenReplayConfigForDuplicate(source *GrokForbiddenReplayConfig) *GrokForbiddenReplayConfig {
	clone := domain.CloneGrokForbiddenReplayConfig(source)
	if clone != nil {
		clone.Revision = uuid.NewString()
	}
	return clone
}
