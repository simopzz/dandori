package domain

// WithPast is withPast, for the tests of package domain_test.
func (l KitchenLedger) WithPast(ms []Movement) KitchenLedger { return l.withPast(ms) }
