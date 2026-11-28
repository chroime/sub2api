package service

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

const (
	grokForbiddenReplayTTL           = 60 * time.Second
	grokForbiddenReplaySweepInterval = 4096
	grokForbiddenReplayMaxEntries    = 16384
	GrokForbiddenReplayScopeRequest  = "request"
)

type grokForbiddenReplayEntry struct {
	failures     []time.Time
	blockedUntil time.Time
	expiresAt    time.Time
	order        *list.Element
}

// Short-lived process-local state. The cap and insertion order bound memory
// even when clients submit a large number of distinct requests.
type grokForbiddenReplayStore struct {
	mu           sync.Mutex
	requests     map[string]*grokForbiddenReplayEntry
	order        *list.List
	insertsSince int
	maxEntries   int
}

var globalGrokForbiddenReplayStore = newGrokForbiddenReplayStore()

func newGrokForbiddenReplayStore() *grokForbiddenReplayStore {
	return &grokForbiddenReplayStore{requests: make(map[string]*grokForbiddenReplayEntry), order: list.New(), maxEntries: grokForbiddenReplayMaxEntries}
}

type grokForbiddenReplayCompiledRule struct {
	policy      domain.GrokForbiddenReplayRule
	fingerprint string
}

// One guard represents one inbound request, including any account failover.
// Upstream bodies are classified immediately and never retained in the guard.
type GrokForbiddenReplayGuard struct {
	rules          []grokForbiddenReplayCompiledRule
	store          *grokForbiddenReplayStore
	outcomeMu      sync.Mutex
	lastUpstream   int
	matched        uint32
	finishedCalled atomic.Bool
	blockedRuleID  string
}

type grokForbiddenReplayGuardContextKey struct{}

func NewGrokForbiddenReplayGuard(apiKeyID int64, path string, body []byte) *GrokForbiddenReplayGuard {
	return newGrokForbiddenReplayGuardWithStore(globalGrokForbiddenReplayStore, apiKeyID, path, body)
}

func newGrokForbiddenReplayGuardWithStore(store *grokForbiddenReplayStore, apiKeyID int64, path string, body []byte) *GrokForbiddenReplayGuard {
	return newGrokForbiddenReplayGuardWithConfigAndStore(store, apiKeyID, 0, path, body, nil)
}

func NewGrokForbiddenReplayGuardWithConfig(apiKeyID, groupID int64, path string, body []byte, config *domain.GrokForbiddenReplayConfig) *GrokForbiddenReplayGuard {
	return newGrokForbiddenReplayGuardWithConfigAndStore(globalGrokForbiddenReplayStore, apiKeyID, groupID, path, body, config)
}

func newGrokForbiddenReplayGuardWithConfigAndStore(store *grokForbiddenReplayStore, apiKeyID, groupID int64, path string, body []byte, config *domain.GrokForbiddenReplayConfig) *GrokForbiddenReplayGuard {
	guard := &GrokForbiddenReplayGuard{store: store}
	normalized, err := domain.NormalizeGrokForbiddenReplayConfig(config)
	if normalized == nil || err != nil {
		defaults := domain.DefaultGrokForbiddenReplayConfig()
		normalized = &defaults
	}
	if !normalized.Enabled {
		return guard
	}
	// Include both the policy and its generation: changing it or toggling off/on
	// must not resurrect a fingerprint left by an older configuration.
	policyJSON, _ := json.Marshal(normalized)
	policyHash := sha256.Sum256(policyJSON)
	prefix := strconv.FormatInt(groupID, 10) + "\x00" + strconv.FormatInt(apiKeyID, 10) + "\x00" + path + "\x00" + hex.EncodeToString(policyHash[:]) + "\x00"
	var canonical []byte
	for _, rule := range normalized.Rules {
		if !rule.Enabled {
			continue
		}
		fingerprintBody := body
		if rule.RequestMatch == "json" {
			if canonical == nil {
				canonical = canonicalGrokReplayJSON(body)
			}
			fingerprintBody = canonical
		}
		h := sha256.New()
		_, _ = h.Write([]byte(prefix + rule.ID + "\x00"))
		_, _ = h.Write(fingerprintBody)
		guard.rules = append(guard.rules, grokForbiddenReplayCompiledRule{policy: rule, fingerprint: hex.EncodeToString(h.Sum(nil))})
	}
	return guard
}

func WithGrokForbiddenReplayGuard(ctx context.Context, guard *GrokForbiddenReplayGuard) context.Context {
	if ctx == nil || guard == nil {
		return ctx
	}
	return context.WithValue(ctx, grokForbiddenReplayGuardContextKey{}, guard)
}

func grokForbiddenReplayGuardFromContext(ctx context.Context) *GrokForbiddenReplayGuard {
	if ctx == nil {
		return nil
	}
	guard, _ := ctx.Value(grokForbiddenReplayGuardContextKey{}).(*GrokForbiddenReplayGuard)
	return guard
}

// Only the final upstream response counts. A later success or other error
// clears both the earlier status and all of its matched rules.
func recordGrokForbiddenReplayUpstreamStatus(ctx context.Context, statusCode int, responseBody ...[]byte) {
	guard := grokForbiddenReplayGuardFromContext(ctx)
	var body []byte
	if len(responseBody) > 0 {
		body = responseBody[0]
	}
	guard.RecordUpstreamStatus(statusCode, body)
}

// RecordUpstreamStatus reports the terminal response seen so far. A later
// response replaces its classification when another account is attempted.
func (guard *GrokForbiddenReplayGuard) RecordUpstreamStatus(statusCode int, body []byte) {
	if guard == nil || statusCode <= 0 {
		return
	}
	var matched uint32
	if statusCode == http.StatusForbidden {
		body = grokForbiddenReplayErrorPayload(body)
		var errorText string
		var contentPolicy bool
		for i, rule := range guard.rules {
			matches := false
			switch rule.policy.ErrorMatch {
			case "all":
				matches = true
			case "content_policy":
				if !contentPolicy {
					contentPolicy = isGrokContentPolicyRejection(statusCode, body)
				}
				matches = contentPolicy
			case "keywords":
				if errorText == "" {
					errorText = grokForbiddenReplayErrorText(body)
				}
				for _, keyword := range rule.policy.Keywords {
					if strings.Contains(errorText, keyword) {
						matches = true
						break
					}
				}
			}
			if matches {
				matched |= 1 << i
			}
		}
	}
	guard.outcomeMu.Lock()
	guard.lastUpstream = statusCode
	guard.matched = matched
	guard.outcomeMu.Unlock()
}

func (g *GrokForbiddenReplayGuard) Blocked(now time.Time) (time.Duration, string, bool) {
	if g == nil || g.store == nil || len(g.rules) == 0 {
		return 0, "", false
	}
	s := g.store
	s.mu.Lock()
	defer s.mu.Unlock()
	var longest time.Duration
	g.blockedRuleID = ""
	for _, rule := range g.rules {
		entry := s.requests[rule.fingerprint]
		if entry == nil {
			continue
		}
		if !entry.expiresAt.After(now) {
			s.deleteLocked(rule.fingerprint)
			continue
		}
		if remaining := entry.blockedUntil.Sub(now); remaining > longest {
			longest = remaining
			g.blockedRuleID = rule.policy.ID
		}
	}
	if longest > 0 {
		return longest, GrokForbiddenReplayScopeRequest, true
	}
	return 0, "", false
}

func (g *GrokForbiddenReplayGuard) BlockedRuleID() string {
	if g == nil {
		return ""
	}
	return g.blockedRuleID
}

func (g *GrokForbiddenReplayGuard) Finish(clientGone bool, now time.Time) bool {
	if g == nil || g.store == nil || !g.finishedCalled.CompareAndSwap(false, true) {
		return false
	}
	g.outcomeMu.Lock()
	status, matched := g.lastUpstream, g.matched
	g.outcomeMu.Unlock()
	if clientGone || status != http.StatusForbidden {
		return false
	}
	recorded := false
	for i, rule := range g.rules {
		if matched&(1<<i) != 0 && g.store.recordForbidden(rule, now) {
			recorded = true
		}
	}
	return recorded
}

func (s *grokForbiddenReplayStore) recordForbidden(rule grokForbiddenReplayCompiledRule, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.requests[rule.fingerprint]
	if entry != nil && entry.blockedUntil.After(now) {
		return false
	}
	if entry != nil && !entry.expiresAt.After(now) {
		s.deleteLocked(rule.fingerprint)
		entry = nil
	}
	if entry == nil {
		if len(s.requests) >= s.maxEntries {
			if s.order.Front() != nil {
				s.deleteLocked(s.order.Front().Value.(string))
			}
		}
		entry = &grokForbiddenReplayEntry{order: s.order.PushBack(rule.fingerprint)}
		s.requests[rule.fingerprint] = entry
	}
	s.order.MoveToBack(entry.order)
	cutoff := now.Add(-time.Duration(rule.policy.WindowSeconds) * time.Second)
	kept := entry.failures[:0]
	for _, failure := range entry.failures {
		if failure.After(cutoff) {
			kept = append(kept, failure)
		}
	}
	entry.failures = append(kept, now)
	entry.expiresAt = now.Add(time.Duration(rule.policy.WindowSeconds) * time.Second)
	if len(entry.failures) >= rule.policy.Threshold {
		entry.failures = nil
		entry.blockedUntil = now.Add(time.Duration(rule.policy.CooldownSeconds) * time.Second)
		entry.expiresAt = entry.blockedUntil
	}
	s.insertsSince++
	if s.insertsSince >= grokForbiddenReplaySweepInterval {
		s.insertsSince = 0
		s.sweepLocked(now)
	}
	return true
}

func (s *grokForbiddenReplayStore) deleteLocked(key string) {
	if entry := s.requests[key]; entry != nil {
		s.order.Remove(entry.order)
		delete(s.requests, key)
	}
}

func (s *grokForbiddenReplayStore) sweepLocked(now time.Time) {
	for key, entry := range s.requests {
		if !entry.expiresAt.After(now) {
			s.deleteLocked(key)
		}
	}
}

// Read only recognized error code/message fields, never arbitrary echoed input.
func grokForbiddenReplayErrorText(body []byte) string {
	var payload any
	if json.Unmarshal(body, &payload) != nil {
		return strings.ToLower(string(body))
	}
	var parts []string
	var visit func(any, int)
	visit = func(value any, depth int) {
		if depth > 8 {
			return
		}
		switch value := value.(type) {
		case string:
			parts = append(parts, value)
		case map[string]any:
			for _, key := range []string{"code", "error_code", "type", "category", "message", "detail", "reason"} {
				if text, ok := value[key].(string); ok {
					parts = append(parts, text)
				}
			}
			for _, key := range []string{"error", "errors", "response"} {
				visit(value[key], depth+1)
			}
		case []any:
			for _, child := range value {
				visit(child, depth+1)
			}
		}
	}
	visit(payload, 0)
	return strings.ToLower(strings.Join(parts, "\n"))
}

// Project an error response onto recognized string error fields before any
// matcher runs. Malformed JSON-looking responses cannot safely distinguish
// errors from echoed request data, so only the "all 403" rule matches them.
func grokForbiddenReplayErrorPayload(body []byte) []byte {
	var payload any
	if json.Unmarshal(body, &payload) != nil {
		trimmed := strings.TrimSpace(string(body))
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			return nil
		}
		return body
	}
	var project func(any, int) any
	project = func(value any, depth int) any {
		if depth > 8 {
			return nil
		}
		switch value := value.(type) {
		case string:
			return value
		case map[string]any:
			out := map[string]any{}
			for _, key := range []string{"code", "error_code", "type", "category", "message", "detail", "reason"} {
				if text, ok := value[key].(string); ok {
					out[key] = text
				}
			}
			for _, key := range []string{"error", "errors"} {
				if nested := project(value[key], depth+1); nested != nil {
					out[key] = nested
				}
			}
			if response, ok := value["response"].(map[string]any); ok {
				envelope := map[string]any{}
				for _, key := range []string{"error", "errors"} {
					if nested := project(response[key], depth+1); nested != nil {
						envelope[key] = nested
					}
				}
				if len(envelope) > 0 {
					out["response"] = envelope
				}
			}
			return out
		case []any:
			out := make([]any, 0, len(value))
			for _, child := range value {
				if nested := project(child, depth+1); nested != nil {
					out = append(out, nested)
				}
			}
			return out
		default:
			return nil
		}
	}
	filtered, _ := json.Marshal(project(payload, 0))
	return filtered
}
