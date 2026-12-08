package aggregate

// The records nagent added from v0.9.0 on (RFP addendum B). Each is read
// for numbers and for words matched against the closed sets below; no
// other field of them is read.

var noticeOutcomes = setOf("started", "held_at_bound")

// noticeTurn is nagent's record of notices that arrived with no text of
// the operator's (v0.10.0).
type noticeTurn struct {
	Outcome string `json:"outcome"`
	Notices int    `json:"notices"`
	Chain   int    `json:"chain"`
}

// noticeTurn ends the operator's turn where notices started a turn of
// their own: nagent writes the record, then the notices as a runtime note,
// and the rounds that follow answer the notices, not the operator. Notices
// held back at the bound start nothing. A record outside the period ends
// what was open and starts nothing that is counted, as a message does.
func (s *sessionState) noticeTurn(n noticeTurn, counted bool) {
	nt := s.a.rt.NoticeTurns
	started := n.Outcome == "started"
	if counted && nt != nil {
		nt.ByOutcome[closedSet(n.Outcome, noticeOutcomes)]++
		if started {
			nt.Notices += max(n.Notices, 0)
			nt.MaxChain = max(nt.MaxChain, n.Chain)
		}
	}
	if !started {
		return
	}
	s.endTurn()
	s.endNotice()
	s.inNotice = counted
}

func (s *sessionState) endNotice() {
	if s.inNotice {
		s.a.noticeRounds = append(s.a.noticeRounds, float64(s.noticeRounds))
	}
	s.inNotice, s.noticeRounds = false, 0
}
