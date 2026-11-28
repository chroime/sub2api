package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupHandlerGrokForbiddenReplayFullAndSimpleMode(t *testing.T) {
	for _, simple := range []bool{false, true} {
		svc := newStubAdminService()
		var router *gin.Engine
		if simple {
			router = newSimpleModeGroupRouter(svc)
		} else {
			handler := NewGroupHandler(svc, nil, nil)
			router = gin.New()
			router.POST("/groups", handler.Create)
			router.PUT("/groups/:id", handler.Update)
		}
		for _, enabled := range []bool{false, true} {
			for _, method := range []string{http.MethodPost, http.MethodPut} {
				policy := domain.DefaultGrokForbiddenReplayConfig()
				policy.Enabled = enabled
				policy.Rules[0].Threshold = 3
				payload := map[string]any{"name": "guard", "platform": "grok", "rate_multiplier": 1, "grok_forbidden_replay_config": policy}
				body, err := json.Marshal(payload)
				require.NoError(t, err)
				path := "/groups"
				if method == http.MethodPut {
					path += "/52"
				}
				request := httptest.NewRequest(method, path, bytes.NewReader(body))
				request.Header.Set("Content-Type", "application/json")
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, request)
				require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
				if method == http.MethodPost {
					require.Equal(t, &policy, svc.createdGroups[len(svc.createdGroups)-1].GrokForbiddenReplayConfig)
				} else {
					require.Equal(t, &policy, svc.updatedGroups[len(svc.updatedGroups)-1].GrokForbiddenReplayConfig)
				}
			}
		}
	}
}

func TestGroupHandlerSimpleModeReturnsGrokForbiddenReplayPolicy(t *testing.T) {
	policy := domain.DefaultGrokForbiddenReplayConfig()
	policy.Enabled = false
	data, err := json.Marshal(groupForSimpleMode(&service.Group{ID: 52, Platform: service.PlatformGrok, GrokForbiddenReplayConfig: &policy}))
	require.NoError(t, err)
	var payload struct {
		Policy *service.GrokForbiddenReplayConfig `json:"grok_forbidden_replay_config"`
	}
	require.NoError(t, json.Unmarshal(data, &payload))
	require.Equal(t, &policy, payload.Policy)
}
