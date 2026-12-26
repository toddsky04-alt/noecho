package tokens

import (
	"fmt"
	"math"
	"unicode"
)

// Estimate returns a fast, deterministic BPE-calibrated token count estimate.
// It distinguishes prose words, code identifiers (camelCase/snake_case), numbers,
// punctuation clusters, and CJK runes to stay closely aligned with modern LLM tokenizers
// without loading multi-megabyte vocabulary tables.
func Estimate(s string) int {
	if len(s) == 0 {
		return 0
	}

	var count float64
	runes := []rune(s)
	n := len(runes)
	i := 0

	for i < n {
		r := runes[i]

		// Collapse runs of horizontal whitespace; newlines are usually 1 token or merged.
		if r == '\n' {
			count += 0.5
			i++
			continue
		}
		if unicode.IsSpace(r) {
			for i < n && unicode.IsSpace(runes[i]) && runes[i] != '\n' {
				i++
			}
			continue
		}

		// CJK / non-Latin scripts typically map to ~1.5 tokens per character in BPE.
		if r > 0x2E7F {
			count += 1.5
			i++
			continue
		}

		// Alphanumeric token (words, identifiers, numbers).
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			start := i
			digitsOnly := unicode.IsDigit(r)
			subwords := 1
			for i < n && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_') {
				if i > start {
					prev := runes[i-1]
					cur := runes[i]
					if cur == '_' && i+1 < n {
						subwords++
					} else if unicode.IsLower(prev) && unicode.IsUpper(cur) {
						subwords++
					}
					if !unicode.IsDigit(cur) {
						digitsOnly = false
					}
				}
				i++
			}
			length := i - start
			if digitsOnly {
				// BPE groups 1-3 digits per token.
				count += math.Ceil(float64(length) / 3.0)
			} else if subwords > 1 {
				// Identifier split across camelCase/snake_case boundaries.
				count += float64(subwords) * 1.05
			} else if length <= 4 {
				count += 1.0
			} else {
				count += math.Ceil(float64(length) / 4.2)
			}
			continue
		}

		// Punctuation / operators: common pairs (==, !=, ->, ::, //) merge into 1 token.
		start := i
		for i < n && !unicode.IsSpace(runes[i]) && !unicode.IsLetter(runes[i]) && !unicode.IsDigit(runes[i]) && runes[i] != '_' && runes[i] <= 0x2E7F {
			i++
		}
		punctLen := i - start
		count += math.Ceil(float64(punctLen) / 2.0)
	}

	est := int(math.Round(count))
	if est < 1 {
		return 1
	}
	return est
}

// ModelRate represents input token pricing in USD per 1 million input tokens.
type ModelRate struct {
	Name            string
	InputPerMillion float64
}

// DefaultRates lists representative 2026 frontier & fast coding model input rates.
var DefaultRates = []ModelRate{
	{Name: "Frontier (e.g. Opus / Pro)", InputPerMillion: 5.00},
	{Name: "Standard (e.g. Sonnet / GPT)", InputPerMillion: 3.00},
	{Name: "Fast (e.g. Flash / Haiku)", InputPerMillion: 0.50},
}

// EstimateCostUSD returns the estimated input token cost in USD at the given rate per 1M tokens.
func EstimateCostUSD(tokenCount int, inputPerMillion float64) float64 {
	if tokenCount <= 0 || inputPerMillion <= 0 {
		return 0
	}
	return (float64(tokenCount) / 1_000_000.0) * inputPerMillion
}

// FormatCount formats a token count compactly (e.g. 12450 -> "12.5k").
func FormatCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000.0)
	case n >= 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000.0)
	case n >= 1_000:
		return fmt.Sprintf("%.2fk", float64(n)/1_000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// SavingsPercent returns the percentage reduction from raw to emitted tokens.
func SavingsPercent(raw, emitted int) float64 {
	if raw <= 0 {
		return 0
	}
	saved := raw - emitted
	if saved < 0 {
		return 0
	}
	return (float64(saved) / float64(raw)) * 100.0
}
