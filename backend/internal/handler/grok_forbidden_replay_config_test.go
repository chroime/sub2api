package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGrokForbiddenReplayHandlerDisabledAndGroupIsolation(t *testing.T) {
	keyID := time.Now().UnixNano()
	body := []byte(`{"model":"grok","input":"handler replay test"}`)
	newContext := func() (*gin.Context, *httptest.ResponseRecorder) {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		return ctx, recorder
	}
	writer := func(c *gin.Context, status int, kind, message string) {
		c.JSON(status, gin.H{"type": kind, "message": message})
	}
	group := &service.Group{ID: 52, Platform: service.PlatformGrok}
	seeded := service.NewGrokForbiddenReplayGuardWithConfig(keyID, group.ID, "/v1/responses", body, nil)
	seeded.RecordUpstreamStatus(403, nil)
	require.True(t, seeded.Finish(false, time.Now()))
	replay, recorder := newContext()
	_, blocked := beginGrokForbiddenReplayGuard(replay, nil, keyID, service.PlatformGrok, body, writer, group)
	require.True(t, blocked)
	require.Equal(t, 429, recorder.Code)
	require.NotEmpty(t, recorder.Header().Get("Retry-After"))
	group.GrokForbiddenReplayConfig = &service.GrokForbiddenReplayConfig{Enabled: false}
	off, _ := newContext()
	_, blocked = beginGrokForbiddenReplayGuard(off, nil, keyID, service.PlatformGrok, body, writer, group)
	require.False(t, blocked)
	other, _ := newContext()
	_, blocked = beginGrokForbiddenReplayGuard(other, nil, keyID, service.PlatformGrok, body, writer, &service.Group{ID: 53})
	require.False(t, blocked)
}
