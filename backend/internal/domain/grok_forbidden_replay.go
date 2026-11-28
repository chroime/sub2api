package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const GrokForbiddenReplayMaxRules = 16

// A nil configuration preserves the legacy one-403/60-second policy. Revision
// is assigned by the admin service, never trusted from an API write.
type GrokForbiddenReplayConfig struct {
	Enabled  bool                      `json:"enabled"`
	Revision string                    `json:"revision,omitempty"`
	Rules    []GrokForbiddenReplayRule `json:"rules"`
}

type GrokForbiddenReplayRule struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	ErrorMatch      string   `json:"error_match"`
	Keywords        []string `json:"keywords"`
	RequestMatch    string   `json:"request_match"`
	Threshold       int      `json:"threshold"`
	WindowSeconds   int      `json:"window_seconds"`
	CooldownSeconds int      `json:"cooldown_seconds"`
}

func DefaultGrokForbiddenReplayConfig() GrokForbiddenReplayConfig {
	return GrokForbiddenReplayConfig{Enabled: true, Rules: []GrokForbiddenReplayRule{{
		ID: "default", Enabled: true, ErrorMatch: "all", Keywords: []string{}, RequestMatch: "exact",
		Threshold: 1, WindowSeconds: 60, CooldownSeconds: 60,
	}}}
}

func CloneGrokForbiddenReplayConfig(config *GrokForbiddenReplayConfig) *GrokForbiddenReplayConfig {
	if config == nil {
		return nil
	}
	clone := *config
	clone.Rules = make([]GrokForbiddenReplayRule, len(config.Rules))
	for i, rule := range config.Rules {
		clone.Rules[i] = rule
		clone.Rules[i].Keywords = append([]string{}, rule.Keywords...)
	}
	return &clone
}

func NormalizeGrokForbiddenReplayConfig(config *GrokForbiddenReplayConfig) (*GrokForbiddenReplayConfig, error) {
	config = CloneGrokForbiddenReplayConfig(config)
	if config == nil {
		return nil, nil
	}
	if len(config.Rules) > GrokForbiddenReplayMaxRules {
		return nil, fmt.Errorf("403 replay protection supports at most %d rules", GrokForbiddenReplayMaxRules)
	}
	ids := make(map[string]struct{}, len(config.Rules))
	active := 0
	for i := range config.Rules {
		rule := &config.Rules[i]
		rule.ID = strings.TrimSpace(rule.ID)
		rule.Name = strings.TrimSpace(rule.Name)
		if rule.ID == "" || utf8.RuneCountInString(rule.ID) > 64 {
			return nil, fmt.Errorf("403 replay rule %d requires an ID of 1–64 characters", i+1)
		}
		if _, ok := ids[rule.ID]; ok {
			return nil, fmt.Errorf("403 replay rule ID %q is duplicated", rule.ID)
		}
		ids[rule.ID] = struct{}{}
		if utf8.RuneCountInString(rule.Name) > 128 {
			return nil, fmt.Errorf("403 replay rule %q name exceeds 128 characters", rule.ID)
		}
		if rule.Enabled {
			active++
		}
		switch rule.ErrorMatch {
		case "all", "content_policy", "keywords":
		default:
			return nil, fmt.Errorf("403 replay rule %q error_match must be all, content_policy, or keywords", rule.ID)
		}
		switch rule.RequestMatch {
		case "exact", "json":
		default:
			return nil, fmt.Errorf("403 replay rule %q request_match must be exact or json", rule.ID)
		}
		if rule.Threshold < 1 || rule.Threshold > 100 {
			return nil, fmt.Errorf("403 replay rule %q threshold must be between 1 and 100", rule.ID)
		}
		if rule.WindowSeconds < 1 || rule.WindowSeconds > 3600 {
			return nil, fmt.Errorf("403 replay rule %q window_seconds must be between 1 and 3600", rule.ID)
		}
		if rule.CooldownSeconds < 1 || rule.CooldownSeconds > 86400 {
			return nil, fmt.Errorf("403 replay rule %q cooldown_seconds must be between 1 and 86400", rule.ID)
		}
		if len(rule.Keywords) > 32 {
			return nil, fmt.Errorf("403 replay rule %q supports at most 32 keywords", rule.ID)
		}
		keywords := make([]string, 0, len(rule.Keywords))
		seen := map[string]struct{}{}
		for _, keyword := range rule.Keywords {
			keyword = strings.ToLower(strings.TrimSpace(keyword))
			if keyword == "" || utf8.RuneCountInString(keyword) > 256 {
				return nil, fmt.Errorf("403 replay rule %q keywords require 1–256 characters", rule.ID)
			}
			if _, ok := seen[keyword]; !ok {
				keywords = append(keywords, keyword)
				seen[keyword] = struct{}{}
			}
		}
		rule.Keywords = keywords
		if rule.ErrorMatch == "keywords" && len(rule.Keywords) == 0 {
			return nil, fmt.Errorf("403 replay rule %q requires at least one keyword", rule.ID)
		}
	}
	if config.Enabled && active == 0 {
		return nil, fmt.Errorf("403 replay protection requires at least one enabled rule")
	}
	return config, nil
}
