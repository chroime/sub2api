//go:build unit

package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBuildContentModerationInput_OriginalRequestOverrideBorrowsSnapshot(t *testing.T) {
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	original := []byte(`{"model":"gpt-image-1","prompt":"draw","system":"full instructions","messages":[{"role":"user","content":"earlier"}],"tools":[{"type":"extension"}],"vendor_extension":{"large_id":9007199254740993}}`)
	reduced := []byte(`{"prompt":"draw"}`)
	c.Set(contentModerationRequestBodyContextKey, original)

	input := buildContentModerationInput(c, nil, middleware2.AuthSubject{}, service.ContentModerationProtocolOpenAIImages, "gpt-image-1", reduced)

	require.Equal(t, reduced, input.Body, "moderation must keep using the reduced payload")
	require.Equal(t, original, input.RequestBody, "evidence must include unknown fields, history, system and tools")
	require.Same(t, &original[0], &input.RequestBody[0], "synchronous input borrows the immutable body until an async boundary owns a copy")
	c.Set(contentModerationRequestBodyContextKey, []byte(`{"prompt":"later"}`))
	require.Equal(t, original, input.RequestBody, "replacing context metadata must preserve the borrowed original")
}

func TestBuildContentModerationInput_NoOriginalOverrideUsesBodyFallback(t *testing.T) {
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	body := []byte(`{"messages":[{"role":"system","content":"instructions"},{"role":"user","content":"earlier"},{"role":"assistant","content":"answer"},{"role":"user","content":"latest"}],"tools":[{"type":"function","function":{"name":"lookup"}}],"extension":true}`)

	input := buildContentModerationInput(c, nil, middleware2.AuthSubject{}, service.ContentModerationProtocolOpenAIChat, "gpt-5", body)

	require.Equal(t, body, input.Body)
	require.Empty(t, input.RequestBody, "the service falls back to Body when there is no separate original")
}

func TestOpenAIGatewayHandlerImages_ModerationLogsOriginalJSON(t *testing.T) {
	body := []byte(`{"model":"gpt-image-1","prompt":"capture-blocked-prompt","size":"1024x1024","system":"instructions","messages":[{"role":"user","content":"history"}],"tools":[{"type":"extension"}],"vendor_extension":{"large_id":9007199254740993}}`)
	repo := &contentModerationHandlerTestRepo{}
	h := &OpenAIGatewayHandler{
		gatewayService:      &service.OpenAIGatewayService{},
		billingCacheService: &service.BillingCacheService{},
		apiKeyService:       &service.APIKeyService{},
		concurrencyHelper:   &ConcurrencyHelper{concurrencyService: &service.ConcurrencyService{}},
		contentModerationService: service.NewContentModerationService(
			&contentModerationHandlerSettingRepo{values: map[string]string{
				service.SettingKeyRiskControlEnabled:      "true",
				service.SettingKeyContentModerationConfig: `{"enabled":true,"mode":"pre_block","all_groups":true,"blocked_keywords":["capture-blocked-prompt"]}`,
			}}, repo, nil, nil, nil, nil, nil, nil,
		),
	}
	h.securityAuditCoordinator = securityaudit.NewCoordinator(securityaudit.NewLegacyModerationAdapter(h.contentModerationService), nil)
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{ID: 9, Group: &service.Group{AllowImageGeneration: true}})
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 10})

	h.Images(c)

	require.Equal(t, http.StatusForbidden, c.Writer.Status())
	require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
	log := repo.logSnapshot()[0]
	require.NotNil(t, log.InputContent)
	require.JSONEq(t, string(body), *log.InputContent)
	require.Contains(t, *log.InputContent, "9007199254740993", "extension integers must retain precision")
	require.Equal(t, "capture-blocked-prompt", log.InputExcerpt)
}

func TestOpenAIGatewayHandlerImages_SafetyLogsOriginalJSON(t *testing.T) {
	body := []byte(`{"model":"gpt-image-1","prompt":"draw","size":"1024x1024","quality":"high","vendor_extension":{"history":["earlier"],"large_id":9007199254740993}}`)
	rec, repo := runOpenAIImagesWithRequest(t, http.StatusBadRequest, `{"error":{"message":"Your request was rejected by the safety system."}}`, "/v1/images/generations", "application/json", body)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
	log := repo.logSnapshot()[0]
	require.NotNil(t, log.InputContent)
	require.JSONEq(t, string(body), *log.InputContent)
	require.Contains(t, *log.InputContent, "9007199254740993")
}

func TestOpenAIGatewayHandlerImages_SafetyLogsLosslessMultipart(t *testing.T) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("model", "gpt-image-1"))
	require.NoError(t, w.WriteField("prompt", "draw"))
	require.NoError(t, w.WriteField("vendor_extension", "preserve this unknown part"))
	file, err := w.CreateFormFile("image", "input.png")
	require.NoError(t, err)
	_, err = file.Write([]byte{0x89, 'P', 'N', 'G', 0, 0xff})
	require.NoError(t, err)
	require.NoError(t, w.Close())
	body := bytes.Clone(buf.Bytes())

	rec, repo := runOpenAIImagesWithRequest(t, http.StatusBadRequest, `{"error":{"message":"Your request was rejected by the safety system."}}`, "/v1/images/edits", w.FormDataContentType(), body)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
	log := repo.logSnapshot()[0]
	require.NotNil(t, log.InputContent)
	require.True(t, utf8.ValidString(*log.InputContent))
	require.NotContains(t, *log.InputContent, "\x00")
	var snapshot struct {
		Encoding string `json:"encoding"`
		Body     string `json:"body"`
	}
	require.NoError(t, json.Unmarshal([]byte(*log.InputContent), &snapshot))
	require.Equal(t, "base64", snapshot.Encoding)
	decoded, err := base64.StdEncoding.DecodeString(snapshot.Body)
	require.NoError(t, err)
	require.Equal(t, body, decoded, "all multipart fields, headers and binary bytes must survive")
}

// Pause the asynchronous service before it snapshots the record, so mutation of
// the caller's buffer and recycling of gin.Context are deterministic.
type requestBodyBlockingSettings struct {
	*contentModerationHandlerSettingRepo
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *requestBodyBlockingSettings) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	r.once.Do(func() { close(r.entered) })
	select {
	case <-r.release:
		return r.contentModerationHandlerSettingRepo.GetMultiple(ctx, keys)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func newRequestBodyCaptureService(t *testing.T) (*service.ContentModerationService, *contentModerationHandlerTestRepo, <-chan struct{}, func()) {
	t.Helper()
	settings := &requestBodyBlockingSettings{
		contentModerationHandlerSettingRepo: &contentModerationHandlerSettingRepo{values: map[string]string{
			service.SettingKeyRiskControlEnabled:      "true",
			service.SettingKeyContentModerationConfig: `{"enabled":false,"mode":"off","all_groups":true}`,
		}},
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(settings.release) })
	t.Cleanup(release)
	repo := &contentModerationHandlerTestRepo{}
	svc := service.NewContentModerationService(settings, repo, nil, nil, nil, nil, nil, nil)
	return svc, repo, settings.entered, release
}

func TestRecordCyberPolicyIfMarked_CapturesRequestBeforeGoroutine(t *testing.T) {
	for _, body := range []string{
		`{"model":"gpt-5","system":"instructions","messages":[{"role":"user","content":"earlier"},{"role":"assistant","content":"answer"},{"role":"user","content":"latest"}],"tools":[{"type":"function","name":"lookup"}],"extension":true}`,
		`{"type":"response.create","model":"gpt-5","instructions":"system","input":[{"role":"user","content":"earlier"},{"role":"assistant","content":"answer"},{"role":"user","content":"latest"}],"tools":[{"type":"function","name":"lookup"}],"extension":true}`,
		"",
	} {
		t.Run(body, func(t *testing.T) {
			svc, repo, entered, release := newRequestBodyCaptureService(t)
			h := &OpenAIGatewayHandler{contentModerationService: svc}
			c := newTestGinContext()
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			service.MarkOpsCyberPolicy(c, service.CyberPolicyMark{Message: "blocked", Body: `{"error":{"code":"cyber_policy"}}`, UpstreamStatus: http.StatusBadRequest})
			requestBody := []byte(body)

			h.recordCyberPolicyIfMarked(c, nil, nil, nil, "gpt-5", false, requestBody, service.ChannelUsageFields{}, "")
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("asynchronous evidence recording did not start")
			}
			clear(requestBody)
			clearCyberPolicyTurnState(c)
			c.Request = nil
			release()

			require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
			log := repo.logSnapshot()[0]
			if body == "" {
				require.Nil(t, log.InputContent, "an upstream error is not a captured client request")
			} else {
				require.NotNil(t, log.InputContent)
				require.JSONEq(t, body, *log.InputContent)
			}
		})
	}
}

func TestRecordOpenAIImagesSafetyRefusal_CapturesRequestBeforeGoroutine(t *testing.T) {
	for _, body := range []string{`{"model":"gpt-image-1","prompt":"draw","vendor_extension":{"preserve":true}}`, ""} {
		t.Run(body, func(t *testing.T) {
			svc, repo, entered, release := newRequestBodyCaptureService(t)
			h := &OpenAIGatewayHandler{contentModerationService: svc}
			c := newTestGinContext()
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			requestBody := []byte(body)
			c.Set(contentModerationRequestBodyContextKey, requestBody)

			h.recordOpenAIImagesSafetyRefusal(c, nil, nil, "gpt-image-1", "draw", &service.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Your request was rejected by the safety system."})
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("asynchronous evidence recording did not start")
			}
			clear(requestBody)
			c.Request = nil
			release()

			require.Eventually(t, func() bool { return len(repo.logSnapshot()) == 1 }, time.Second, time.Millisecond)
			log := repo.logSnapshot()[0]
			if body == "" {
				require.Nil(t, log.InputContent, "the prompt alone is not a captured full request")
			} else {
				require.NotNil(t, log.InputContent)
				require.JSONEq(t, body, *log.InputContent)
			}
		})
	}
}
