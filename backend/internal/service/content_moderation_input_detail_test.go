package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestContentModerationFullRequestPreservesHistoryAndTail(t *testing.T) {
	body, err := json.Marshal(map[string]any{
		"system": "system instructions",
		"messages": []map[string]any{
			{"role": "user", "content": "historical user input"},
			{"role": "assistant", "content": "historical assistant answer"},
			{"role": "tool", "content": "tool result"},
			{"role": "user", "content": strings.Repeat("完整输入", 4000) + "TAIL_MARKER"},
		},
		"tools": []map[string]any{{"name": "weather", "description": "tool definition"}},
	})
	require.NoError(t, err)
	log := (&ContentModerationService{}).buildLog(ContentModerationCheckInput{Body: body}, defaultContentModerationConfig(), ContentModerationActionAllow, false, "", 0, nil, "short excerpt", nil, nil, "")
	require.NotNil(t, log.InputContent)
	require.JSONEq(t, string(body), *log.InputContent)
	require.Equal(t, "short excerpt", log.InputExcerpt)
	encoded, err := json.Marshal(log)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "TAIL_MARKER", "full request must not leak into list responses")
}

func TestContentModerationFullRequestUsesOriginalBodyAndPreservesSensitiveValues(t *testing.T) {
	body := []byte(`{"messages":[{"role":"system","content":"system"},{"role":"user","content":"hello sk-proj-1234567890abcdef https://example.invalid/private?token=sample-token-12345"}],"tools":[{"name":"lookup"}],"authorization":"Bearer sample-access-token-1234567890","password":"sample-password-1234567890"}`)
	input := ContentModerationCheckInput{Body: []byte(`{"prompt":"reduced moderation payload"}`), RequestBody: body}
	log := (&ContentModerationService{}).buildLog(input, defaultContentModerationConfig(), ContentModerationActionAllow, false, "", 0, nil, "excerpt", nil, nil, "")
	require.NotNil(t, log.InputContent)
	require.True(t, json.Valid([]byte(*log.InputContent)))
	require.Contains(t, *log.InputContent, "system")
	require.Contains(t, *log.InputContent, "lookup")
	require.JSONEq(t, string(body), *log.InputContent)
	require.NotContains(t, *log.InputContent, "[已脱敏]")
	require.NotContains(t, *log.InputContent, "reduced moderation payload")
}

func TestContentModerationFullRequestMissingBodyRemainsUnavailable(t *testing.T) {
	log := (&ContentModerationService{}).buildLog(ContentModerationCheckInput{}, defaultContentModerationConfig(), ContentModerationActionAllow, false, "", 0, nil, "historic summary", nil, nil, "")
	require.Nil(t, log.InputContent)
}

func TestContentModerationFullRequestPreservesWhitespaceAndNumericPrecision(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"\n  indented code\n\n"}],"user_id":9007199254740993,"threshold":0.10000000000000001}`)
	content := contentModerationRequestSnapshot(body)
	require.NotNil(t, content)
	require.JSONEq(t, string(body), *content)
	require.Contains(t, *content, "9007199254740993")
	require.Contains(t, *content, "0.10000000000000001")
}

func TestContentModerationFullRequestPreservesBinaryBodies(t *testing.T) {
	for _, body := range [][]byte{{'x', 0, 0xff, '\n'}, {'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'}} {
		content := contentModerationRequestSnapshot(body)
		require.NotNil(t, content)
		var stored struct {
			Encoding string `json:"encoding"`
			Body     string `json:"body"`
		}
		require.NoError(t, json.Unmarshal([]byte(*content), &stored))
		require.Equal(t, "base64", stored.Encoding)
		decoded, err := base64.StdEncoding.DecodeString(stored.Body)
		require.NoError(t, err)
		require.Equal(t, body, decoded)
	}
}

func TestContentModerationFullRequestPreservesDuplicateMembers(t *testing.T) {
	body := []byte(`{"prompt":"blocked first prompt","prompt":"harmless second prompt","messages":[{"role":"user","content":"first","content":"second"}],"amount":0.10000000000000001}`)
	content := contentModerationRequestSnapshot(body)
	require.NotNil(t, content)
	var compact bytes.Buffer
	require.NoError(t, json.Compact(&compact, []byte(*content)))
	require.Equal(t, string(body), compact.String(), "all member occurrences and numeric lexemes must survive")
}

func TestContentModerationFullRequestPreservesSensitiveMemberNamesAndEscapes(t *testing.T) {
	body := []byte(`{"extension":{"sk-proj-1234567890abcdef":"first","sk-proj-abcdef1234567890":"second"},"escaped":"sk\u002dproj\u002d1234567890abcdef"}`)
	content := contentModerationRequestSnapshot(body)
	require.NotNil(t, content)
	require.True(t, json.Valid([]byte(*content)))
	var compact bytes.Buffer
	require.NoError(t, json.Compact(&compact, []byte(*content)))
	require.Equal(t, string(body), compact.String())
	require.NotContains(t, *content, "[已脱敏]")
}

func TestContentModerationFullRequestPreservesSensitivePlainText(t *testing.T) {
	body := "  api_key=sample-key-1234567890 password=sample-password-1234567890\nBearer sample-access-token-1234567890 https://example.invalid/private?token=sample-token-12345\n"
	content := contentModerationRequestSnapshot([]byte(body))
	require.NotNil(t, content)
	require.Equal(t, body, *content)
}

func TestContentModerationFullRequestSnapshotsAsyncInput(t *testing.T) {
	svc := &ContentModerationService{asyncQueue: make(chan contentModerationTask, 1)}
	cfg := defaultContentModerationConfig()
	body := []byte(`{"messages":[{"role":"user","content":"original"}]}`)
	svc.enqueueAsync(ContentModerationCheckInput{Body: body}, cfg, ContentModerationInput{Text: "original"}, "hash")
	copy(body, []byte(strings.Repeat("x", len(body))))
	queue := svc.asyncQueueOf()
	require.NotNil(t, queue)
	task := <-queue
	log := svc.buildLog(task.input, cfg, ContentModerationActionAllow, false, "", 0, nil, task.content.Text, nil, nil, "")
	require.NotNil(t, log.InputContent)
	require.Contains(t, *log.InputContent, "original")
}

func TestContentModerationFullRequestImageAndCyberEvidence(t *testing.T) {
	svc, repo := newImageSafetyTestService(t, map[string]string{
		SettingKeyRiskControlEnabled: "true", SettingKeyContentModerationConfig: `{"enabled":false,"mode":"off","all_groups":true}`,
	})
	body := []byte(`{"model":"gpt-image-2","prompt":"draw something","size":"1024x1024","extra":{"trace":"keep this"}}`)
	in := imageSafetyTestInput(nil)
	in.RequestBody = body
	svc.RecordImageSafetyEvent(context.Background(), in)
	svc.RecordCyberPolicyEvent(context.Background(), CyberPolicyRecordInput{RequestBody: body, Model: "gpt-image-2", LogOnly: true})
	logs := repo.snapshotLogs()
	require.Len(t, logs, 2)
	for _, log := range logs {
		require.NotNil(t, log.InputContent)
		require.JSONEq(t, string(body), *log.InputContent)
	}
}
