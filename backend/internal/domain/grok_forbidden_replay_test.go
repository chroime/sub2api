package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGrokForbiddenReplayConfigDefaultsAndClone(t *testing.T) {
	config := DefaultGrokForbiddenReplayConfig()
	require.True(t, config.Enabled)
	require.Len(t, config.Rules, 1)
	require.Equal(t, 1, config.Rules[0].Threshold)
	require.Equal(t, 60, config.Rules[0].WindowSeconds)
	require.Equal(t, 60, config.Rules[0].CooldownSeconds)
	config.Rules[0].Keywords = []string{"private"}
	clone := CloneGrokForbiddenReplayConfig(&config)
	clone.Rules[0].Keywords[0] = "changed"
	require.Equal(t, "private", config.Rules[0].Keywords[0])
	require.Nil(t, CloneGrokForbiddenReplayConfig(nil))
}

func TestGrokForbiddenReplayConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*GrokForbiddenReplayConfig)
	}{
		{"zero threshold", func(c *GrokForbiddenReplayConfig) { c.Rules[0].Threshold = 0 }},
		{"large threshold", func(c *GrokForbiddenReplayConfig) { c.Rules[0].Threshold = 101 }},
		{"zero window", func(c *GrokForbiddenReplayConfig) { c.Rules[0].WindowSeconds = 0 }},
		{"large window", func(c *GrokForbiddenReplayConfig) { c.Rules[0].WindowSeconds = 3601 }},
		{"large cooldown", func(c *GrokForbiddenReplayConfig) { c.Rules[0].CooldownSeconds = 86401 }},
		{"unknown error match", func(c *GrokForbiddenReplayConfig) { c.Rules[0].ErrorMatch = "regex" }},
		{"unknown request match", func(c *GrokForbiddenReplayConfig) { c.Rules[0].RequestMatch = "prompt" }},
		{"keywords required", func(c *GrokForbiddenReplayConfig) { c.Rules[0].ErrorMatch = "keywords" }},
		{"duplicate ids", func(c *GrokForbiddenReplayConfig) { c.Rules = append(c.Rules, c.Rules[0]) }},
		{"too many rules", func(c *GrokForbiddenReplayConfig) { c.Rules = make([]GrokForbiddenReplayRule, 17) }},
		{"long name", func(c *GrokForbiddenReplayConfig) { c.Rules[0].Name = strings.Repeat("名", 129) }},
		{"empty enabled policy", func(c *GrokForbiddenReplayConfig) { c.Rules = nil }},
		{"no active rule", func(c *GrokForbiddenReplayConfig) { c.Rules[0].Enabled = false }},
		{"disabled invalid rule", func(c *GrokForbiddenReplayConfig) { c.Enabled = false; c.Rules[0].Threshold = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := DefaultGrokForbiddenReplayConfig()
			tc.mutate(&config)
			_, err := NormalizeGrokForbiddenReplayConfig(&config)
			require.Error(t, err)
		})
	}
	disabled, err := NormalizeGrokForbiddenReplayConfig(&GrokForbiddenReplayConfig{Enabled: false})
	require.NoError(t, err)
	require.False(t, disabled.Enabled)
	require.Empty(t, disabled.Rules)
	legacy, err := NormalizeGrokForbiddenReplayConfig(nil)
	require.NoError(t, err)
	require.Nil(t, legacy)
	config := DefaultGrokForbiddenReplayConfig()
	config.Rules[0].ErrorMatch = "keywords"
	config.Rules[0].Keywords = []string{" Policy ", "policy", "QUOTA"}
	normalized, err := NormalizeGrokForbiddenReplayConfig(&config)
	require.NoError(t, err)
	require.Equal(t, []string{"policy", "quota"}, normalized.Rules[0].Keywords)
}
