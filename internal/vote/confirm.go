package vote

// Status is a monitor's current state plus a possible new state that is
// waiting to be confirmed.
type Status struct {
	State   string
	Pending string // a different state seen in the last rounds
	Count   int    // how many rounds in a row saw Pending
}

// Confirm adds one round's state to s and returns the new status.
// changed is true when the monitor's State changed.
//
// A new state only sticks once confirmations rounds in a row have seen it,
// so a brief blip does not flip the state back and forth. A round with an
// Unknown state (nobody reported) changes nothing. A monitor whose state is
// still Unknown takes the first real state straight away.
func Confirm(s Status, round string, confirmations int) (next Status, changed bool) {
	if round == Unknown {
		return s, false
	}
	if s.State == Unknown {
		return Status{State: round}, true
	}
	if round == s.State {
		return Status{State: s.State}, false // any pending change was a blip
	}

	if round == s.Pending {
		s.Count++
	} else {
		s.Pending = round
		s.Count = 1
	}

	if s.Count >= max(confirmations, 1) {
		return Status{State: round}, true
	}
	return s, false
}
