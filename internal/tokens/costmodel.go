package tokens

import "math"

// ProviderPricing defines realistic two-tier prompt-cache pricing per 1M input tokens.
// Rates reflect published 2026 API structures:
//   - InputPerMillion: standard uncached input token price (p_in)
//   - CacheWriteMult:  multiplier for newly written cached prefix tokens (w_c)
//   - CacheReadMult:   multiplier for cache-hit prefix reads (r_c)
//   - MinCacheTokens:  minimum prefix length before caching activates
type ProviderPricing struct {
	Name            string  `json:"name"`
	InputPerMillion float64 `json:"input_per_million"`
	CacheWriteMult  float64 `json:"cache_write_mult"`
	CacheReadMult   float64 `json:"cache_read_mult"`
	MinCacheTokens  int     `json:"min_cache_tokens"`
}

// StandardProviders provides representative multi-provider pricing schedules.
var StandardProviders = []ProviderPricing{
	{
		Name:            "Anthropic-Tier",
		InputPerMillion: 3.00,
		CacheWriteMult:  1.25,
		CacheReadMult:   0.10,
		MinCacheTokens:  1024,
	},
	{
		Name:            "OpenAI-Tier",
		InputPerMillion: 2.50,
		CacheWriteMult:  1.00,
		CacheReadMult:   0.50,
		MinCacheTokens:  1024,
	},
	{
		Name:            "Gemini-Tier",
		InputPerMillion: 1.25,
		CacheWriteMult:  1.00,
		CacheReadMult:   0.25,
		MinCacheTokens:  1024,
	},
}

// TurnInput describes the prompt token flow for one turn of an agent trajectory.
type TurnInput struct {
	// EmittedTokens is the number of new tokens appended on this turn (tool output + assistant reasoning).
	EmittedTokens int
	// PrefixInvalidated indicates whether an earlier message in the prompt prefix was mutated/trimmed
	// before this turn (e.g. by a history-rewriting proxy), forcing a full cache miss & re-prefill.
	PrefixInvalidated bool
	// TrimmedHistoryTokens is the number of tokens removed from prior turns when PrefixInvalidated is true.
	TrimmedHistoryTokens int
}

// TrajectoryCost summarizes total token load, cache behavior, and effective USD cost across T turns.
type TrajectoryCost struct {
	Provider             string  `json:"provider"`
	Turns                int     `json:"turns"`
	TotalEmittedTokens   int     `json:"total_emitted_tokens"`
	FinalContextTokens   int     `json:"final_context_tokens"`
	CumulativeInputTok   int     `json:"cumulative_input_tokens"`
	UncachedWriteTokens  int     `json:"uncached_write_tokens"`
	CachedReadTokens     int     `json:"cached_read_tokens"`
	CacheInvalidations   int     `json:"cache_invalidations"`
	EffectiveCacheHitPct float64 `json:"effective_cache_hit_pct"`
	UncachedCostUSD      float64 `json:"uncached_cost_usd"`
	CachedCostUSD        float64 `json:"cached_cost_usd"`
}

// SimulateTrajectoryCost computes exact cumulative attention tokens and two-tier
// prompt-cached API cost across an agent trajectory.
//
// systemPrefixTokens is the static system prompt + tool schema prefix present on every turn.
// assistantOverheadPerTurn models fixed assistant reasoning + tool-call tokens per turn.
func SimulateTrajectoryCost(
	pricing ProviderPricing,
	systemPrefixTokens int,
	assistantOverheadPerTurn int,
	turns []TurnInput,
) TrajectoryCost {
	res := TrajectoryCost{
		Provider: pricing.Name,
		Turns:    len(turns),
	}

	activeHistory := systemPrefixTokens
	cachedPrefix := 0

	for i, tr := range turns {
		turnNew := tr.EmittedTokens + assistantOverheadPerTurn
		res.TotalEmittedTokens += tr.EmittedTokens

		if tr.PrefixInvalidated && i > 0 {
			res.CacheInvalidations++
			activeHistory -= tr.TrimmedHistoryTokens
			if activeHistory < systemPrefixTokens {
				activeHistory = systemPrefixTokens
			}
			// Mutating any historical message after the system prompt invalidates the
			// cached trajectory prefix back to the static system prompt boundary.
			cachedPrefix = systemPrefixTokens
			if cachedPrefix < pricing.MinCacheTokens {
				cachedPrefix = 0
			}
		}

		// Prompt sent on this turn consists of activeHistory + turnNew.
		promptLen := activeHistory + turnNew
		res.CumulativeInputTok += promptLen

		var cacheRead, uncachedWrite int
		if cachedPrefix >= pricing.MinCacheTokens {
			cacheRead = cachedPrefix
			if cacheRead > activeHistory {
				cacheRead = activeHistory
			}
			uncachedWrite = promptLen - cacheRead
		} else {
			cacheRead = 0
			uncachedWrite = promptLen
		}

		res.CachedReadTokens += cacheRead
		res.UncachedWriteTokens += uncachedWrite

		// Advance active history and cache watermark for the next turn.
		activeHistory = promptLen
		if activeHistory >= pricing.MinCacheTokens {
			cachedPrefix = activeHistory
		}
	}

	res.FinalContextTokens = activeHistory
	if res.CumulativeInputTok > 0 {
		res.EffectiveCacheHitPct = (float64(res.CachedReadTokens) / float64(res.CumulativeInputTok)) * 100.0
	}

	rate := pricing.InputPerMillion / 1_000_000.0
	res.UncachedCostUSD = float64(res.CumulativeInputTok) * rate
	res.CachedCostUSD = (float64(res.UncachedWriteTokens)*pricing.CacheWriteMult +
		float64(res.CachedReadTokens)*pricing.CacheReadMult) * rate

	// Round to clean precision for deterministic reporting.
	res.EffectiveCacheHitPct = math.Round(res.EffectiveCacheHitPct*100) / 100
	return res
}
