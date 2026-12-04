package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type moderationInputDetailRepo struct {
	service.ContentModerationRepository
	item *service.ContentModerationLogInput
	err  error
}

func (r *moderationInputDetailRepo) GetLogInput(context.Context, int64) (*service.ContentModerationLogInput, error) {
	return r.item, r.err
}

func TestContentModerationInputDetailHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	full := `{"messages":[{"role":"system","content":"full request"}]}`
	for _, tt := range []struct {
		name, id string
		item     *service.ContentModerationLogInput
		err      error
		status   int
		want     string
	}{
		{"full", "7", &service.ContentModerationLogInput{ID: 7, InputContent: &full}, nil, 200, `\"full request\"`},
		{"legacy", "7", &service.ContentModerationLogInput{ID: 7}, nil, 200, `"input_content":null`},
		{"missing", "99", nil, service.ErrContentModerationLogNotFound, 404, ""},
		{"invalid", "abc", nil, nil, 400, ""},
		{"zero", "0", nil, nil, 400, ""},
		{"negative", "-1", nil, nil, 400, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewContentModerationService(nil, &moderationInputDetailRepo{item: tt.item, err: tt.err}, nil, nil, nil, nil, nil, nil)
			defer svc.Stop()
			router := gin.New()
			router.GET("/logs/:id/input", NewContentModerationHandler(svc).GetLogInput)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/logs/"+tt.id+"/input", nil))
			require.Equal(t, tt.status, w.Code)
			if tt.want != "" {
				require.Contains(t, w.Body.String(), tt.want)
			}
		})
	}
}
