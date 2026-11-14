package ai

import (
	"fmt"

	"ssg/game"
	"ssg/model"
)

// planPeace applies the server's deterministic peace policy (game.AcceptPeace)
// to every contacted, non-eliminated empire the AI is at war with:
//   - a pending peace offer from that empire is accepted or rejected;
//   - otherwise, when the policy would accept a peace offer from that empire,
//     the AI offers peace itself. A human target then gets a pending offer to
//     accept or reject; an AI target answers at once with the same policy.
//
// Colony counts and battles come from the AI's own visible view.
func planPeace(snapshot *VisibleGame, me *model.Player, d *Decision) {
	myColonies := len(myPlanets(snapshot, me.ID))
	for _, contact := range me.Contacts {
		if !contact.AtWar {
			continue
		}
		other := findPlayer(snapshot, contact.PlayerID)
		if other == nil || other.Eliminated {
			continue
		}
		in := game.PeacePolicyInputFor(me.ID, other.ID, snapshot.CurrentTurn, myColonies, len(myPlanets(snapshot, other.ID)), snapshot.BattleReports)
		accept, reason := game.AcceptPeace(in)
		switch {
		case contact.PeaceOfferReceived && accept:
			d.Commands.AcceptPeace = append(d.Commands.AcceptPeace, &model.AnswerPeaceCommand{PlayerID: other.ID})
			d.Notes = append(d.Notes, fmt.Sprintf("diplomacy: accepting peace from %s (%s)", other.Name, reason))
		case contact.PeaceOfferReceived:
			d.Commands.RejectPeace = append(d.Commands.RejectPeace, &model.AnswerPeaceCommand{PlayerID: other.ID})
			d.Notes = append(d.Notes, fmt.Sprintf("diplomacy: rejecting peace from %s (%s)", other.Name, reason))
		case contact.PeaceOfferSent:
			// Still waiting for their answer.
		case accept:
			d.Commands.OfferPeace = append(d.Commands.OfferPeace, &model.OfferPeaceCommand{PlayerID: other.ID})
			d.Notes = append(d.Notes, fmt.Sprintf("diplomacy: offering peace to %s (%s)", other.Name, reason))
		}
	}
}
