package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func TestGatewayRoutesGeminiInstallsUsageProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	var names []string
	r.Use(func(c *gin.Context) { names = c.HandlerNames(); c.AbortWithStatus(http.StatusNoContent) })
	RegisterGatewayRoutes(r, &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: &handler.OpenAIGatewayHandler{}, AsyncImage: handler.NewAsyncImageHandler(nil, nil)}, servermiddleware.APIKeyAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil, nil, nil, nil, &config.Config{})
	for _, path := range []string{"/v1beta/models/gemini-test:generateContent", "/antigravity/v1beta/models/gemini-test:streamGenerateContent"} {
		rec := httptest.NewRecorder()
		names = nil
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		found := false
		for _, name := range names {
			if strings.Contains(name, "DownstreamUsageProjection") {
				found = true
			}
		}
		if !found {
			t.Errorf("POST %s has no downstream usage projection: %v", path, names)
		}
	}
}
