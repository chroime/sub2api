//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestContentModerationBodyBudgetSynchronousInputBorrowsBody(t *testing.T) {
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	body := []byte(`{"prompt":"draw","extension":"full original"}`)
	c.Set(contentModerationRequestBodyContextKey, body)
	input := buildContentModerationInput(c, nil, middleware2.AuthSubject{}, service.ContentModerationProtocolOpenAIImages, "gpt-image-1", []byte(`{"prompt":"draw"}`))
	require.Same(t, &body[0], &input.RequestBody[0], "synchronous construction must not copy an upload before feature checks")
}

type bodyBudgetPromptEngine struct {
	mode  securityaudit.Mode
	input securityaudit.Request
}

func (p *bodyBudgetPromptEngine) EffectiveMode() securityaudit.Mode { return p.mode }
func (p *bodyBudgetPromptEngine) Enqueue(_ context.Context, req securityaudit.Request) error {
	p.input = req
	return nil
}
func (p *bodyBudgetPromptEngine) Evaluate(_ context.Context, req securityaudit.Request) (*securityaudit.PromptDecision, error) {
	p.input = req
	return &securityaudit.PromptDecision{Kind: securityaudit.DecisionAllow}, nil
}

func TestContentModerationBodyBudgetPromptAuditDoesNotCopyLegacyEvidence(t *testing.T) {
	for _, mode := range []securityaudit.Mode{securityaudit.ModeAsync, securityaudit.ModeBlocking} {
		t.Run(string(mode), func(t *testing.T) {
			repo := &contentModerationHandlerTestRepo{}
			svc := service.NewContentModerationService(&contentModerationHandlerSettingRepo{values: map[string]string{
				service.SettingKeyRiskControlEnabled:      "true",
				service.SettingKeyContentModerationConfig: `{"enabled":true,"mode":"pre_block","all_groups":true,"blocked_keywords":["blocked"]}`,
			}}, repo, nil, nil, nil, nil, nil, nil)
			defer svc.Stop()
			prompt := &bodyBudgetPromptEngine{mode: mode}
			coordinator := securityaudit.NewCoordinator(securityaudit.NewLegacyModerationAdapter(svc), prompt)
			c := newTestGinContext()
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			c.Set(contentModerationRequestBodyContextKey, []byte(`{"prompt":"blocked","extension":"full original"}`))
			decision := runSecurityAudit(c, nil, coordinator, svc, nil, middleware2.AuthSubject{}, service.ContentModerationProtocolOpenAIImages, "gpt-image-1", []byte(`{"prompt":"blocked"}`), "http")
			require.False(t, decision.AllowNextStage)
			require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
			require.Contains(t, *repo.logSnapshot()[0].InputContent, "full original", "the legacy adapter must still receive the complete request")
			require.Empty(t, prompt.input.RequestBody, "prompt-only cloning must not copy or retain the full legacy evidence upload")
		})
	}
}

func TestContentModerationBodyBudgetPostUpstreamOwnsReservation(t *testing.T) {
	for _, cyber := range []bool{false, true} {
		t.Run(map[bool]string{false: "image_safety", true: "cyber"}[cyber], func(t *testing.T) {
			svc, repo, entered, releaseService := newRequestBodyCaptureService(t)
			t.Cleanup(func() { releaseService(); svc.Stop() })
			body := []byte(`{"prompt":"draw","extension":"original body"}`)
			limit := int64(len(body))
			budget := pkghttputil.NewBodyMemoryBudget(limit)
			ctx, releaseRequest := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			defer releaseRequest()
			c := newTestGinContext()
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil).WithContext(ctx)
			c.Set(contentModerationRequestBodyContextKey, body)
			h := &OpenAIGatewayHandler{contentModerationService: svc}
			if cyber {
				service.MarkOpsCyberPolicy(c, service.CyberPolicyMark{Message: "blocked", UpstreamStatus: http.StatusBadRequest})
				h.recordCyberPolicyIfMarked(c, nil, nil, nil, "gpt-image-1", false, body, service.ChannelUsageFields{}, "")
			} else {
				h.recordOpenAIImagesSafetyRefusal(c, nil, nil, "gpt-image-1", "draw", &service.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Your request was rejected by the safety system."})
			}
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("post-upstream recording did not start")
			}
			clear(body)
			releaseRequest()
			probe, releaseProbe := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
			defer releaseProbe()
			require.ErrorIs(t, pkghttputil.ReserveRequestBodyMemory(probe, limit), pkghttputil.ErrRequestBodyMemoryBudget, "the background copy must survive handler release on its own reservation")
			releaseService()
			require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
			require.Contains(t, *repo.logSnapshot()[0].InputContent, "original body")
			require.Eventually(t, func() bool { return pkghttputil.ReserveRequestBodyMemory(probe, limit) == nil }, time.Second, time.Millisecond, "post-upstream completion must release its copy")
		})
	}
}

func TestContentModerationBodyBudgetPostUpstreamExhaustionKeepsEvent(t *testing.T) {
	svc, repo, _, releaseService := newRequestBodyCaptureService(t)
	t.Cleanup(svc.Stop)
	releaseService()
	body := []byte(`{"prompt":"draw","extension":"cannot retain this copy"}`)
	budget := pkghttputil.NewBodyMemoryBudget(1)
	ctx, releaseRequest := pkghttputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer releaseRequest()
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil).WithContext(ctx)
	c.Set(contentModerationRequestBodyContextKey, body)
	h := &OpenAIGatewayHandler{contentModerationService: svc}
	h.recordOpenAIImagesSafetyRefusal(c, nil, nil, "gpt-image-1", "draw", &service.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Your request was rejected by the safety system."})
	require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
	require.Nil(t, repo.logSnapshot()[0].InputContent, "budget exhaustion must not allocate an uncharged fallback copy")
	require.Equal(t, service.ContentModerationActionImageSafety, repo.logSnapshot()[0].Action)
	require.NoError(t, pkghttputil.ReserveRequestBodyMemory(ctx, 1), "failed reservation must not leak budget")
}
