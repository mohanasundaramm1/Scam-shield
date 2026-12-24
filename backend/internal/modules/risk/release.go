package risk

import "fmt"

// CheckInput is what the release policy needs after a scam check; Residual must be a fresh rescore.
type CheckInput struct {
	Residual    Result
	AnyFlag     bool // any unclear or yes answer, or any disclosed signal
	FirstUse    bool
	KYTRisk     string
	Blocked     bool
	Complete    bool
	ScreeningOK bool
}

// AfterCheck applies the ordered release policy in docs/scam-shield/workflow.md.
func (r *Rules) AfterCheck(in CheckInput) (string, error) {
	switch {
	case in.Blocked || in.Residual.Blocked || in.KYTRisk == "high" || in.KYTRisk == "sanctioned":
		return "blocked", nil
	case in.AnyFlag:
		return "awaiting_callback", nil
	case !in.ScreeningOK, !in.Complete:
		return "held_for_check", nil
	case in.KYTRisk == "medium" || in.Residual.Score >= r.Release.ResidualLimit:
		return "awaiting_callback", nil
	case in.KYTRisk != "low":
		return "", fmt.Errorf("unknown KYT risk")
	case in.FirstUse:
		return "cooling_off", nil
	}
	return "queued", nil
}

var severeSignals = map[string]bool{"remote_access": true, "told_what_to_say": true}

// StaffReleaseTarget says where a two-officer release goes, or "callback_required" when a severe signal still
// lacks a second successful callback at least gapSeconds after the first. callbacks are seconds, oldest first.
func StaffReleaseTarget(firstUse bool, signals []string, callbacks []int64, gapSeconds int64) string {
	severe := false
	for _, s := range signals {
		severe = severe || severeSignals[s]
	}
	if severe && (len(callbacks) < 2 || callbacks[len(callbacks)-1]-callbacks[0] < gapSeconds) {
		return "callback_required"
	}
	if firstUse || severe {
		return "cooling_off"
	}
	return "queued"
}
