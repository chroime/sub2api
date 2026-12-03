package service

// projectGeminiUsageMetadata preserves Gemini's inclusive prompt and separate
// thinking fields while using the same disjoint buckets as customer billing.
func projectGeminiUsageMetadata(usage map[string]any, adjustment TokenUsageAdjustment) bool {
	// Preserve the preexisting native view for image output, which has a
	// separate accounting path from the text-token projection below.
	if details, ok := usage["candidatesTokensDetails"].([]any); ok {
		for _, value := range details {
			if detail, ok := value.(map[string]any); ok && detail["modality"] == "IMAGE" {
				if count, ok := jsonInteger(detail["tokenCount"]); ok && count > 0 {
					return false
				}
			}
		}
	}
	prompt, hasPrompt := jsonInteger(usage["promptTokenCount"])
	cached, hasCache := jsonInteger(usage["cachedContentTokenCount"])
	candidates, hasCandidates := jsonInteger(usage["candidatesTokenCount"])
	thoughts, hasThoughts := jsonInteger(usage["thoughtsTokenCount"])
	if !hasPrompt && !hasCache && !hasCandidates && !hasThoughts {
		return false
	}

	nonCache := max(prompt-cached, 0)
	rawOutput := sumTokenCounts(candidates, thoughts)
	projectedPrompt, projectedOutput, projectedCache, _, applied := projectUsageBuckets(
		adjustment, nonCache, cached, 0, rawOutput,
	)
	if !applied {
		return false
	}

	// Billing rounds the combined output once. Give the remaining tokens to
	// candidates so independent thinking/candidate rounding cannot inflate it.
	outputMultiplier := downstreamOutputScaleMultiplier(adjustment)
	projectedThoughts := min(adjustedTokenCount(thoughts, outputMultiplier), projectedOutput)
	projectedCandidates := projectedOutput - projectedThoughts
	if hasPrompt {
		usage["promptTokenCount"] = projectedPrompt
	}
	if hasCache {
		usage["cachedContentTokenCount"] = projectedCache
	}
	if hasCandidates {
		usage["candidatesTokenCount"] = projectedCandidates
	}
	if hasThoughts {
		usage["thoughtsTokenCount"] = projectedThoughts
	}
	if total, ok := jsonInteger(usage["totalTokenCount"]); ok {
		// Keep tokens represented only by provider extensions; projecting the
		// known billing buckets must not silently discard other usage.
		rawKnown := sumTokenCounts(sumTokenCounts(nonCache, cached), rawOutput)
		extra := max(total-rawKnown, 0)
		usage["totalTokenCount"] = sumTokenCounts(sumTokenCounts(projectedPrompt, projectedOutput), extra)
	}

	inputMultiplier := downstreamCacheScaleMultiplier(adjustment)
	projectGeminiTokenDetails(usage, "promptTokensDetails", sumTokenCounts(nonCache, cached), projectedPrompt, inputMultiplier)
	projectGeminiTokenDetails(usage, "cacheTokensDetails", cached, projectedCache, inputMultiplier)
	projectGeminiTokenDetails(usage, "candidatesTokensDetails", candidates, projectedCandidates, outputMultiplier)
	return true
}

// projectGeminiTokenDetails scales reported modality details and bounds their
// sum by the projected parent bucket. Complete breakdowns absorb any rounding
// remainder in their last counter; partial breakdowns remain partial.
func projectGeminiTokenDetails(usage map[string]any, key string, rawTotal, projectedTotal int, multiplier float64) {
	details, ok := usage[key].([]any)
	if !ok {
		return
	}
	rawSum, last := 0, -1
	for i, value := range details {
		detail, ok := value.(map[string]any)
		if !ok {
			continue
		}
		count, ok := jsonInteger(detail["tokenCount"])
		if ok {
			rawSum = sumTokenCounts(rawSum, count)
			if count > 0 {
				last = i
			}
		}
	}
	remaining := projectedTotal
	for i, value := range details {
		detail, ok := value.(map[string]any)
		if !ok {
			continue
		}
		count, ok := jsonInteger(detail["tokenCount"])
		if !ok {
			continue
		}
		projected := min(adjustedTokenCount(count, multiplier), remaining)
		if i == last && rawSum == rawTotal {
			projected = remaining
		}
		detail["tokenCount"] = projected
		remaining -= projected
	}
}
