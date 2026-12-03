package service

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestProjectDownstreamUsageJSONGeminiMetadata(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		adjustment TokenUsageAdjustment
		want       string
		changed    bool
	}{
		{
			name:       "production rounding",
			input:      `{"usageMetadata":{"promptTokenCount":162403,"candidatesTokenCount":9466,"totalTokenCount":171869}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 1.5, MinInputTokens: 100},
			want:       `{"usageMetadata":{"promptTokenCount":243605,"candidatesTokenCount":14199,"totalTokenCount":257804}}`,
			changed:    true,
		},
		{
			name:       "cache and thinking share billing rounding",
			input:      `{"usageMetadata":{"promptTokenCount":6,"cachedContentTokenCount":3,"candidatesTokenCount":3,"thoughtsTokenCount":3,"totalTokenCount":12}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 1.5},
			want:       `{"usageMetadata":{"promptTokenCount":10,"cachedContentTokenCount":5,"candidatesTokenCount":4,"thoughtsTokenCount":5,"totalTokenCount":19}}`,
			changed:    true,
		},
		{
			name:       "modality details remain consistent with their totals",
			input:      `{"usageMetadata":{"promptTokenCount":6,"cachedContentTokenCount":3,"candidatesTokenCount":3,"thoughtsTokenCount":3,"totalTokenCount":12,"promptTokensDetails":[{"modality":"TEXT","tokenCount":3},{"modality":"IMAGE","tokenCount":3}],"cacheTokensDetails":[{"modality":"TEXT","tokenCount":3}],"candidatesTokensDetails":[{"modality":"TEXT","tokenCount":1},{"modality":"AUDIO","tokenCount":2}],"trafficType":"ON_DEMAND"}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 1.5},
			want:       `{"usageMetadata":{"promptTokenCount":10,"cachedContentTokenCount":5,"candidatesTokenCount":4,"thoughtsTokenCount":5,"totalTokenCount":19,"promptTokensDetails":[{"modality":"TEXT","tokenCount":5},{"modality":"IMAGE","tokenCount":5}],"cacheTokensDetails":[{"modality":"TEXT","tokenCount":5}],"candidatesTokensDetails":[{"modality":"TEXT","tokenCount":2},{"modality":"AUDIO","tokenCount":2}],"trafficType":"ON_DEMAND"}}`,
			changed:    true,
		},
		{
			name:       "threshold excludes cache",
			input:      `{"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":950,"candidatesTokenCount":10,"thoughtsTokenCount":5,"totalTokenCount":1015}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2, MinInputTokens: 100},
		},
		{
			name:       "one preserves the wire representation",
			input:      `{"usageMetadata": {"promptTokenCount":1000,"candidatesTokenCount":10}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 1},
		},
		{
			name:       "legacy split multipliers",
			input:      `{"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":20,"candidatesTokenCount":9,"thoughtsTokenCount":6,"totalTokenCount":115}}`,
			adjustment: TokenUsageAdjustment{InputMultiplier: 2, OutputMultiplier: 3, MinInputTokens: 50},
			want:       `{"usageMetadata":{"promptTokenCount":200,"cachedContentTokenCount":40,"candidatesTokenCount":27,"thoughtsTokenCount":18,"totalTokenCount":245}}`,
			changed:    true,
		},
		{
			name:       "metadata without counters",
			input:      `{"usageMetadata":{"trafficType":"ON_DEMAND","promptTokenCount":null}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
		},
		{
			name:       "missing prompt follows billing threshold",
			input:      `{"usageMetadata":{"candidatesTokenCount":10,"thoughtsTokenCount":5}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2, MinInputTokens: 100},
		},
		{
			name:       "cache only preserves missing prompt field",
			input:      `{"usageMetadata":{"cachedContentTokenCount":3,"totalTokenCount":3}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
			want:       `{"usageMetadata":{"cachedContentTokenCount":6,"totalTokenCount":6}}`,
			changed:    true,
		},
		{
			name:       "response envelope and unknown fields survive",
			input:      `{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"totalTokenCount":110,"trafficType":"ON_DEMAND"}},"trace":"keep"}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
			want:       `{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":200,"candidatesTokenCount":20,"totalTokenCount":220,"trafficType":"ON_DEMAND"}},"trace":"keep"}`,
			changed:    true,
		},
		{
			name:       "streaming JSON array",
			input:      `[{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":1,"totalTokenCount":101}},{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"totalTokenCount":110}}]`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
			want:       `[{"usageMetadata":{"promptTokenCount":200,"candidatesTokenCount":2,"totalTokenCount":202}},{"usageMetadata":{"promptTokenCount":200,"candidatesTokenCount":20,"totalTokenCount":220}}]`,
			changed:    true,
		}, {
			name:       "zero modality stays zero when totals round",
			input:      `{"usageMetadata":{"promptTokenCount":6,"cachedContentTokenCount":3,"candidatesTokenCount":3,"thoughtsTokenCount":3,"totalTokenCount":12,"promptTokensDetails":[{"modality":"TEXT","tokenCount":6},{"modality":"AUDIO","tokenCount":0}]}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 1.5},
			want:       `{"usageMetadata":{"promptTokenCount":10,"cachedContentTokenCount":5,"candidatesTokenCount":4,"thoughtsTokenCount":5,"totalTokenCount":19,"promptTokensDetails":[{"modality":"TEXT","tokenCount":10},{"modality":"AUDIO","tokenCount":0}]}}`,
			changed:    true,
		},
		{
			name:       "partial modality details remain partial",
			input:      `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"totalTokenCount":110,"promptTokensDetails":[{"modality":"TEXT","tokenCount":20}]}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
			want:       `{"usageMetadata":{"promptTokenCount":200,"candidatesTokenCount":20,"totalTokenCount":220,"promptTokensDetails":[{"modality":"TEXT","tokenCount":40}]}}`,
			changed:    true,
		},
		{
			name:       "provider extension counters survive",
			input:      `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"toolUsePromptTokenCount":7,"totalTokenCount":117}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
			want:       `{"usageMetadata":{"promptTokenCount":200,"candidatesTokenCount":20,"toolUsePromptTokenCount":7,"totalTokenCount":227}}`,
			changed:    true,
		},
		{
			name:       "image output retains the existing native view",
			input:      `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"totalTokenCount":110,"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":10}]}}`,
			adjustment: TokenUsageAdjustment{UnifiedMultiplier: 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := []byte(tt.input)
			got, changed := ProjectDownstreamUsageJSON(raw, tt.adjustment)
			if string(raw) != tt.input {
				t.Fatal("projection mutated raw upstream bytes")
			}
			if changed != tt.changed {
				t.Fatalf("changed=%v, want %v; response=%s", changed, tt.changed, got)
			}
			want := tt.want
			if !tt.changed {
				want = tt.input
				if string(got) != want {
					t.Fatalf("unchanged response=%s, want %s", got, want)
				}
			}
			var actual, expected any
			if err := json.Unmarshal(got, &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(want), &expected); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("response=%s, want %s", got, want)
			}
		})
	}
}
