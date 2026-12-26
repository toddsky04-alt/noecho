package tokens

import "testing"

func TestTwoTierKVCacheCostModel(t *testing.T) {
	anthropic := StandardProviders[0] // $3/1M, 1.25x write, 0.10x read

	// Append-only trajectory (no prefix invalidations) vs history-mutating proxy (invalidates every turn).
	turnsAppend := make([]TurnInput, 10)
	turnsMutate := make([]TurnInput, 10)
	for i := 0; i < 10; i++ {
		turnsAppend[i] = TurnInput{EmittedTokens: 400}
		turnsMutate[i] = TurnInput{
			EmittedTokens:        400,
			PrefixInvalidated:    i >= 2,
			TrimmedHistoryTokens: 250,
		}
	}

	cAppend := SimulateTrajectoryCost(anthropic, 4000, 150, turnsAppend)
	cMutate := SimulateTrajectoryCost(anthropic, 4000, 150, turnsMutate)

	if cAppend.CacheInvalidations != 0 {
		t.Fatalf("expected 0 invalidations for append-only, got %d", cAppend.CacheInvalidations)
	}
	if cAppend.EffectiveCacheHitPct < 70.0 {
		t.Fatalf("expected high cache hit rate for append-only, got %.2f%%", cAppend.EffectiveCacheHitPct)
	}
	if cMutate.CacheInvalidations != 8 {
		t.Fatalf("expected 8 invalidations for mutating proxy, got %d", cMutate.CacheInvalidations)
	}
	// History mutation breaks prefix caching, making cached API cost HIGHER than append-only!
	if cMutate.CachedCostUSD <= cAppend.CachedCostUSD {
		t.Fatalf("expected history mutation to cost MORE under prompt caching (mutate=$%.6f <= append=$%.6f)",
			cMutate.CachedCostUSD, cAppend.CachedCostUSD)
	}
}
