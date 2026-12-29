package domain

func (l KitchenLedger) WithPast(ms []Movement) KitchenLedger { return l.withPast(ms) }
