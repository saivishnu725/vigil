// Package vote decides a monitor's state from the results of all regions.
// It has no I/O, so every rule can be tested with plain values.
package vote

// The states a monitor can be in.
const (
	Unknown  = "unknown"  // no region voted
	Up       = "up"       // every region that reported saw it healthy
	Degraded = "degraded" // some regions saw a problem, but fewer than the quorum
	Down     = "down"     // at least the quorum of regions saw a problem
)

// Vote is one region's result for one round.
type Vote struct {
	Region  string // region name, used to report where the problem was seen
	Healthy bool
	// Abstain is true when the region could not run the check at all
	// (for example it may not send pings). It is then left out, exactly
	// like a region that did not report.
	Abstain bool
}

// Outcome is the decision for one round.
type Outcome struct {
	State     string
	Failing   []string // names of the regions that saw a problem
	Abstained []string // names of the regions that could not run the check
	Voters    int      // how many regions voted (abstaining regions not included)
}

// Decide works out the state of one round.
//
// Only regions that reported count: a region that stayed silent, or that
// abstained, is left out instead of being counted as "down". quorum is how
// many regions must see a problem for the monitor to be down; 0 or less
// means a majority of the regions that voted. With no votes at all the
// state is Unknown.
func Decide(votes []Vote, quorum int) Outcome {
	var out Outcome
	for _, v := range votes {
		switch {
		case v.Abstain:
			out.Abstained = append(out.Abstained, v.Region)
			continue
		case !v.Healthy:
			out.Failing = append(out.Failing, v.Region)
		}
		out.Voters++
	}
	if out.Voters == 0 {
		out.State = Unknown
		return out
	}

	needed := quorum
	if needed <= 0 {
		needed = out.Voters/2 + 1
	}

	switch {
	case len(out.Failing) >= needed:
		out.State = Down
	case len(out.Failing) > 0:
		out.State = Degraded
	default:
		out.State = Up
	}
	return out
}
