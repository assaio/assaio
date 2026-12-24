package config

import (
	"fmt"
	"math"
)

// pricingModeAPI prices usage at the vendored public API rate table (the default).
// pricingModeSubscription tells assaio the user pays a flat subscription instead, so the
// API-derived cost is only an equivalent estimate, not their actual spend.
const (
	pricingModeAPI          = "api"
	pricingModeSubscription = "subscription"
)

// Pricing lets a user whose real cost is not the public API rate -- a Claude Pro/Max or
// ChatGPT Plus/Pro subscriber, or a negotiated-rate customer -- tell assaio their actual
// basis. Unset (mode "" / "api", zero rates) keeps the default: every cost is a public
// pay-as-you-go API estimate, disclosed as such. This never changes measured token counts,
// only how their monetary equivalent is framed.
type Pricing struct {
	// Mode is "" / "api" (default) or "subscription". Subscription marks the API cost as an
	// equivalent estimate and surfaces the configured rate / monthly cost as the truer figure.
	Mode string `koanf:"mode"`
	// EffectivePerToken is the user's real blended $/token (input+output combined), e.g. a
	// subscription's monthly cost divided by tokens used. Zero (default) means unset.
	EffectivePerToken float64 `koanf:"effective_per_token"`
	// MonthlySubscriptionCost is the flat monthly plan price in dollars, for comparison
	// against API-equivalent spend. Zero (default) means unset.
	MonthlySubscriptionCost float64 `koanf:"monthly_subscription_cost"`
	// MaxUnpricedShare is the share of a store's tokens that may carry no known price
	// before `doctor --strict` fails, 0..1. The default catches a newly adopted model on
	// its second day in a 7-day window and its third in a 30-day one, measured against a
	// real adoption curve; 0 disables the gate.
	MaxUnpricedShare float64 `koanf:"max_unpriced_share"`
}

// DefaultMaxUnpricedShare is the ceiling `doctor --strict` applies when the config sets
// none. It is the one number in this file chosen from data rather than taste: the model
// that took over the maintainer's own store reached 12.0% of a 7-day window on its second
// day and 10.0% of a 30-day window on its third, while the v0.13 drift that hid $15,452.42
// of spend for five weeks sat at 45.5%. A ceiling above ten misses the second day; one at a
// percent fires on a single afternoon's experiment with a model nobody has priced yet.
const DefaultMaxUnpricedShare = 0.05

// Validate checks the pricing mode and that configured rates are non-negative.
func (p Pricing) Validate() error {
	switch p.Mode {
	case "", pricingModeAPI, pricingModeSubscription:
	default:
		return fmt.Errorf("invalid pricing.mode %q (want api|subscription)", p.Mode)
	}
	if !finiteNonNegative(p.EffectivePerToken) {
		return fmt.Errorf("pricing.effective_per_token must be a finite number >= 0, got %g", p.EffectivePerToken)
	}
	if !finiteNonNegative(p.MonthlySubscriptionCost) {
		return fmt.Errorf("pricing.monthly_subscription_cost must be a finite number >= 0, got %g", p.MonthlySubscriptionCost)
	}
	if p.MaxUnpricedShare < 0 || p.MaxUnpricedShare > 1 {
		return fmt.Errorf("pricing.max_unpriced_share must be between 0 and 1, got %g", p.MaxUnpricedShare)
	}
	return nil
}

// finiteNonNegative refuses what YAML spells .inf and .nan: a price that is not a number makes
// every figure derived from it one too.
func finiteNonNegative(v float64) bool { return v >= 0 && !math.IsInf(v, 0) }

// UnpricedCeiling is the share `doctor --strict` fails above, the configured one or the
// default. A configured 0 is the user turning the gate off, not an unset field: koanf gives
// the default before this is ever read, so zero here can only be deliberate.
func (p Pricing) UnpricedCeiling() float64 { return p.MaxUnpricedShare }

// IsSubscription reports whether the user opted into subscription-basis framing.
func (p Pricing) IsSubscription() bool {
	return p.Mode == pricingModeSubscription
}

// Configured reports whether the user supplied any pricing basis at all -- a mode other
// than the API default, or a non-zero effective rate / monthly cost.
func (p Pricing) Configured() bool {
	return p.IsSubscription() || p.EffectivePerToken > 0 || p.MonthlySubscriptionCost > 0
}

// EffectiveWindowCost returns the user's configured effective cost for a token total and
// whether an effective rate is set. It never consults the API table: this is the user's own
// blended rate, the honest counter to the API estimate.
func (p Pricing) EffectiveWindowCost(tokens int64) (cost float64, ok bool) {
	if p.EffectivePerToken <= 0 {
		return 0, false
	}
	return float64(tokens) * p.EffectivePerToken, true
}
