package validator

import "slices"

// SaveRules records the global rule set and returns a function that puts it
// back, so a test that changes the rule set leaves it as it found it even when
// RemoveRule or ReplaceRule misbehaves.
func SaveRules() (restore func()) {
	saved := slices.Clone(specifiedRules)
	return func() { specifiedRules = saved }
}
