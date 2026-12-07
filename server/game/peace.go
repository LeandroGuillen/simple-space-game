package game

import (
	"fmt"
	"math"
	"slices"

	. "ssg/model"
)

// Turn-report kinds for peace. All of them are shown under Diplomacy.
const (
	// TurnEventPeaceOffered is recorded for both empires when a peace offer
	// to a human empire is left pending for an answer.
	TurnEventPeaceOffered = "peace_offered"
	// TurnEventPeaceTreaty is recorded for both empires when peace is made.
	TurnEventPeaceTreaty = "peace_treaty"
	// TurnEventPeaceRejected is recorded for both empires when a peace offer
	// is rejected; the war goes on.
	TurnEventPeaceRejected = "peace_rejected"
	// TurnEventPeaceFailed is recorded for the acting empire when a peace
	// offer, acceptance or rejection could not be applied when the turn
	// resolved (stale target, war declared this turn, ...). It never fails
	// the turn.
	TurnEventPeaceFailed = "peace_failed"
)

// Relation modifiers (plan Q7). The relation between two empires is the sum,
// clamped to RelationMin..RelationMax, and is the same on both sides.
const (
	RelationMin = -100
	RelationMax = 100
	// RelationWarModifier applies while the empires are at war.
	RelationWarModifier = -40
	// RelationBattleModifier applies per battle between the two empires in
	// the last RelationBattleWindowTurns turns.
	RelationBattleModifier = -10
	// RelationBattleWindowTurns counts the current turn and the four before.
	RelationBattleWindowTurns = 5
	// RelationPeaceTreatyModifier applies while a peace treaty is in effect.
	RelationPeaceTreatyModifier = 10
	// RelationTradeModifier and RelationNonAggressionModifier are the plan's
	// values for treaties that are out of scope; they always count 0.
	RelationTradeModifier         = 15
	RelationNonAggressionModifier = 10
)

// ComputeRelation returns the relation score and its breakdown for two
// empires in the given state.
func ComputeRelation(atWar, peaceTreaty bool, recentBattles int) (int, RelationBreakdown) {
	breakdown := RelationBreakdown{RecentBattles: RelationBattleModifier * max(recentBattles, 0)}
	if atWar {
		breakdown.War = RelationWarModifier
	}
	if peaceTreaty && !atWar {
		breakdown.PeaceTreaty = RelationPeaceTreatyModifier
	}
	total := breakdown.War + breakdown.RecentBattles + breakdown.PeaceTreaty + breakdown.Trade + breakdown.NonAggression
	return min(max(total, RelationMin), RelationMax), breakdown
}

// turnIndex converts a stardate (one turn = 0.1) to a whole turn number.
func turnIndex(stardate float64) int {
	return int(math.Round(stardate * 10))
}

func battleInvolves(report *BattleReport, ownerID uint) bool {
	for _, side := range report.Sides {
		if side.OwnerID == ownerID {
			return true
		}
	}
	return false
}

func battleFoughtBetween(report *BattleReport, a, b uint) bool {
	return report != nil && battleInvolves(report, a) && battleInvolves(report, b) &&
		!slices.Contains(report.NonHostilePairs, [2]uint{min(a, b), max(a, b)})
}

// RecentBattlesBetween counts battles fought between a and b in the last
// RelationBattleWindowTurns turns up to currentTurn.
func RecentBattlesBetween(reports []*BattleReport, a, b uint, currentTurn float64) int {
	now := turnIndex(currentTurn)
	count := 0
	for _, report := range reports {
		if !battleFoughtBetween(report, a, b) {
			continue
		}
		age := now - turnIndex(report.Turn)
		if age >= 0 && age < RelationBattleWindowTurns {
			count++
		}
	}
	return count
}

// PeacePolicyInput is what the AI peace policy looks at, from the point of
// view of the AI empire deciding about peace with another empire.
type PeacePolicyInput struct {
	MyColonies    int
	TheirColonies int
	// LostLastBattle is true when the most recent battle between the two
	// empires was won by someone else than the AI.
	LostLastBattle bool
	// WonBattleThisTurn is true when the AI won a battle against that
	// empire in the current turn.
	WonBattleThisTurn bool
	// PostPeaceRelation is the relation the two empires would have with a
	// peace treaty in effect.
	PostPeaceRelation int
}

// AcceptPeace is the deterministic Server AI peace policy (plan Q8). It is
// used both to answer a peace offer and to decide whether to offer peace:
//   - reject if the AI won a battle against that empire this turn and still
//     has more colonies;
//   - accept if the AI is clearly weaker (fewer colonies, or it lost the last
//     battle against that empire), or if the post-peace relation is >= 0;
//   - otherwise reject.
func AcceptPeace(in PeacePolicyInput) (bool, string) {
	switch {
	case in.WonBattleThisTurn && in.MyColonies > in.TheirColonies:
		return false, "won a battle this turn and has more colonies"
	case in.MyColonies < in.TheirColonies:
		return true, "has fewer colonies"
	case in.LostLastBattle:
		return true, "lost the last battle"
	case in.PostPeaceRelation >= 0:
		return true, fmt.Sprintf("post-peace relation %d is not negative", in.PostPeaceRelation)
	default:
		return false, fmt.Sprintf("post-peace relation %d is negative", in.PostPeaceRelation)
	}
}

// PeacePolicyInputFor builds the policy input for selfID considering peace
// with otherID, from colony counts and the battle reports selfID knows of.
func PeacePolicyInputFor(selfID, otherID uint, currentTurn float64, myColonies, theirColonies int, reports []*BattleReport) PeacePolicyInput {
	in := PeacePolicyInput{MyColonies: myColonies, TheirColonies: theirColonies}
	var last *BattleReport
	for _, report := range reports {
		if !battleFoughtBetween(report, selfID, otherID) {
			continue
		}
		if last == nil || turnIndex(report.Turn) > turnIndex(last.Turn) ||
			(turnIndex(report.Turn) == turnIndex(last.Turn) && report.ID > last.ID) {
			last = report
		}
		if turnIndex(report.Turn) == turnIndex(currentTurn) && report.WinnerOwnerID == selfID {
			in.WonBattleThisTurn = true
		}
	}
	if last != nil && last.WinnerOwnerID != 0 && last.WinnerOwnerID != selfID {
		in.LostLastBattle = true
	}
	in.PostPeaceRelation, _ = ComputeRelation(false, true, RecentBattlesBetween(reports, selfID, otherID, currentTurn))
	return in
}

// colonyCount returns how many planets playerID owns.
func (g *Game) colonyCount(playerID uint) int {
	count := 0
	for _, star := range g.Galaxy.Stars {
		if star == nil {
			continue
		}
		for _, planet := range star.Planets {
			if planet != nil && planet.Owner == playerID {
				count++
			}
		}
	}
	return count
}

// aiAcceptsPeace runs the AI peace policy for ai answering other's offer.
func (g *Game) aiAcceptsPeace(ai, other *Player) bool {
	in := PeacePolicyInputFor(ai.ID, other.ID, g.CurrentTurn, g.colonyCount(ai.ID), g.colonyCount(other.ID), g.BattleReports)
	accept, _ := AcceptPeace(in)
	return accept
}

func clearPeaceOffer(contact *Contact) {
	contact.PeaceOfferSent = false
	contact.PeaceOfferReceived = false
	contact.PeaceOfferTurn = 0
}

// peaceOfferPending reports whether a peace offer between the two empires
// (in either direction) is waiting for an answer.
func peaceOfferPending(player *Player, otherID uint) bool {
	contact := contactWith(player, otherID)
	return contact != nil && (contact.PeaceOfferSent || contact.PeaceOfferReceived)
}

// peaceTarget checks an Offer Peace order: a contacted, non-eliminated empire
// the player is at war with, without a pending offer either way.
func (g *Game) peaceTarget(player *Player, targetID uint) (*Player, error) {
	target, err := g.diplomacyTarget(player, targetID, "offer peace to")
	if err != nil {
		return nil, err
	}
	if !atWar(player, targetID) || !atWar(target, player.ID) {
		return nil, fmt.Errorf("cannot offer peace to %s: you are not at war", target.Name)
	}
	if contactWith(player, targetID).PeaceOfferSent {
		return nil, fmt.Errorf("a peace offer to %s is already pending", target.Name)
	}
	if contactWith(player, targetID).PeaceOfferReceived {
		return nil, fmt.Errorf("%s has already offered you peace: accept or reject it", target.Name)
	}
	return target, nil
}

// peaceAnswerTarget checks an Accept/Reject Peace order: offererID must have
// a pending peace offer to the player, and the empires must still be at war.
func (g *Game) peaceAnswerTarget(player *Player, offererID uint) (*Player, error) {
	offerer, err := g.diplomacyTarget(player, offererID, "answer a peace offer from")
	if err != nil {
		return nil, err
	}
	mine, theirs := contactWith(player, offererID), contactWith(offerer, player.ID)
	if !mine.PeaceOfferReceived || !theirs.PeaceOfferSent {
		return nil, fmt.Errorf("%s has no pending peace offer to you", offerer.Name)
	}
	if !mine.AtWar || !theirs.AtWar {
		return nil, fmt.Errorf("you are no longer at war with %s", offerer.Name)
	}
	return offerer, nil
}

// validatePeaceCommands checks Offer/Accept/Reject Peace orders at submit
// time. Each empire may appear only once across the three lists.
func (g *Game) validatePeaceCommands(player *Player, commands Commands) error {
	seen := map[uint]bool{}
	check := func(id uint) error {
		if seen[id] {
			return fmt.Errorf("duplicate peace order for player %d", id)
		}
		seen[id] = true
		return nil
	}
	for _, command := range commands.OfferPeace {
		if command == nil {
			return fmt.Errorf("invalid offer peace command")
		}
		if err := check(command.PlayerID); err != nil {
			return err
		}
		if _, err := g.peaceTarget(player, command.PlayerID); err != nil {
			return err
		}
	}
	for _, list := range [][]*AnswerPeaceCommand{commands.AcceptPeace, commands.RejectPeace} {
		for _, command := range list {
			if command == nil {
				return fmt.Errorf("invalid peace answer command")
			}
			if err := check(command.PlayerID); err != nil {
				return err
			}
			if _, err := g.peaceAnswerTarget(player, command.PlayerID); err != nil {
				return err
			}
		}
	}
	return nil
}

// warDeclaredThisTurn reports whether the war between a and b was declared
// (or auto-declared by a fight or invasion) in the turn being resolved.
func (g *Game) warDeclaredThisTurn(a *Player, bID uint) bool {
	contact := contactWith(a, bID)
	return contact != nil && contact.AtWar && turnIndex(contact.WarSince) == turnIndex(g.CurrentTurn)
}

// makePeace ends the war between a and b with a peace treaty on both sides.
// Slice 3's gate then blocks battles and invasions between them.
func (g *Game) makePeace(a, b *Player) {
	for _, contact := range []*Contact{contactWith(a, b.ID), contactWith(b, a.ID)} {
		contact.AtWar = false
		contact.WarSince = 0
		contact.PeaceTreaty = true
		clearPeaceOffer(contact)
	}
}

func (g *Game) peaceFailed(playerID uint, text string) {
	g.recordTurnEvent(TurnEvent{Owner: playerID, Kind: TurnEventPeaceFailed, Text: text})
}

// resolvePeace applies the turn's Reject, Accept and Offer Peace orders. It
// runs after war declarations, battles (with their auto-declarations) and
// invasions, so a same-turn fight still happens at war. War wins: peace is
// never made between empires whose war was declared this turn. An order that
// is no longer valid is skipped with a peace_failed event for its issuer and
// never fails the turn. Caller holds the write lock.
//
// An offer to an AI (non-human) empire is answered at once by AcceptPeace. An
// offer to a human empire stays pending until they accept or reject it on a
// later turn. Two empires offering each other peace in the same turn make
// peace (as two same-turn declarations of war simply make war).
func (g *Game) resolvePeace(submissions map[uint]Commands, playerIDs []uint) {
	type pair struct{ a, b uint }
	madePeace := map[pair]bool{}
	key := func(a, b uint) pair { return pair{min(a, b), max(a, b)} }

	// Answers to pending offers first.
	for _, playerID := range playerIDs {
		player, err := g.getPlayer(playerID)
		if err != nil {
			continue
		}
		for _, answer := range []struct {
			accept   bool
			commands []*AnswerPeaceCommand
		}{{false, submissions[playerID].RejectPeace}, {true, submissions[playerID].AcceptPeace}} {
			verb := "rejection"
			if answer.accept {
				verb = "acceptance"
			}
			for _, command := range answer.commands {
				if command == nil {
					continue
				}
				offerer, err := g.peaceAnswerTarget(player, command.PlayerID)
				if err != nil {
					g.peaceFailed(playerID, fmt.Sprintf("Your %s of peace with %s could not be applied: %v", verb, g.empireNameFor(player, command.PlayerID), err))
					continue
				}
				if answer.accept && g.warDeclaredThisTurn(player, offerer.ID) {
					clearPeaceOffer(contactWith(player, offerer.ID))
					clearPeaceOffer(contactWith(offerer, player.ID))
					for _, side := range [][2]*Player{{player, offerer}, {offerer, player}} {
						g.peaceFailed(side[0].ID, fmt.Sprintf("No peace with %s: war was declared this turn", side[1].Name))
					}
					continue
				}
				if !answer.accept {
					clearPeaceOffer(contactWith(player, offerer.ID))
					clearPeaceOffer(contactWith(offerer, player.ID))
					g.recordTurnEvent(TurnEvent{Owner: player.ID, Kind: TurnEventPeaceRejected, Text: fmt.Sprintf("You rejected the peace offer from %s; the war goes on", offerer.Name)})
					g.recordTurnEvent(TurnEvent{Owner: offerer.ID, Kind: TurnEventPeaceRejected, Text: fmt.Sprintf("%s rejected your peace offer; the war goes on", player.Name)})
					continue
				}
				g.makePeace(player, offerer)
				madePeace[key(player.ID, offerer.ID)] = true
				g.recordTurnEvent(TurnEvent{Owner: player.ID, Kind: TurnEventPeaceTreaty, Text: fmt.Sprintf("Peace treaty with %s: you accepted their peace offer", offerer.Name)})
				g.recordTurnEvent(TurnEvent{Owner: offerer.ID, Kind: TurnEventPeaceTreaty, Text: fmt.Sprintf("Peace treaty with %s: they accepted your peace offer", player.Name)})
			}
		}
	}

	// New offers, grouped by pair so mutual offers make peace.
	offered := map[pair]map[uint]bool{}
	order := []pair{}
	for _, playerID := range playerIDs {
		player, err := g.getPlayer(playerID)
		if err != nil {
			continue
		}
		for _, command := range submissions[playerID].OfferPeace {
			if command == nil {
				continue
			}
			k := key(playerID, command.PlayerID)
			if madePeace[k] || offered[k][playerID] {
				// Peace was already made this turn (or a duplicate order).
				continue
			}
			target, err := g.peaceTarget(player, command.PlayerID)
			if err != nil {
				g.peaceFailed(playerID, fmt.Sprintf("Your peace offer to %s could not be applied: %v", g.empireNameFor(player, command.PlayerID), err))
				continue
			}
			if g.warDeclaredThisTurn(player, target.ID) {
				g.peaceFailed(playerID, fmt.Sprintf("Your peace offer to %s was withdrawn: war was declared this turn", target.Name))
				continue
			}
			if offered[k] == nil {
				offered[k] = map[uint]bool{}
				order = append(order, k)
			}
			offered[k][playerID] = true
		}
	}
	for _, k := range order {
		a, _ := g.getPlayer(k.a)
		b, _ := g.getPlayer(k.b)
		if offered[k][a.ID] && offered[k][b.ID] {
			g.makePeace(a, b)
			for _, side := range [][2]*Player{{a, b}, {b, a}} {
				g.recordTurnEvent(TurnEvent{Owner: side[0].ID, Kind: TurnEventPeaceTreaty, Text: fmt.Sprintf("Peace treaty with %s: both empires offered peace", side[1].Name)})
			}
			continue
		}
		offerer, target := a, b
		if offered[k][b.ID] {
			offerer, target = b, a
		}
		if target.IsHuman {
			mine, theirs := contactWith(offerer, target.ID), contactWith(target, offerer.ID)
			mine.PeaceOfferSent, mine.PeaceOfferTurn = true, g.CurrentTurn
			theirs.PeaceOfferReceived, theirs.PeaceOfferTurn = true, g.CurrentTurn
			g.recordTurnEvent(TurnEvent{Owner: offerer.ID, Kind: TurnEventPeaceOffered, Text: fmt.Sprintf("You offered peace to %s; awaiting their answer", target.Name)})
			g.recordTurnEvent(TurnEvent{Owner: target.ID, Kind: TurnEventPeaceOffered, Text: fmt.Sprintf("%s offers peace: accept or reject it on the Diplomacy screen", offerer.Name)})
			continue
		}
		if g.aiAcceptsPeace(target, offerer) {
			g.makePeace(offerer, target)
			g.recordTurnEvent(TurnEvent{Owner: offerer.ID, Kind: TurnEventPeaceTreaty, Text: fmt.Sprintf("Peace treaty with %s: they accepted your peace offer", target.Name)})
			g.recordTurnEvent(TurnEvent{Owner: target.ID, Kind: TurnEventPeaceTreaty, Text: fmt.Sprintf("Peace treaty with %s: you accepted their peace offer", offerer.Name)})
			continue
		}
		g.recordTurnEvent(TurnEvent{Owner: offerer.ID, Kind: TurnEventPeaceRejected, Text: fmt.Sprintf("%s rejected your peace offer; the war goes on", target.Name)})
		g.recordTurnEvent(TurnEvent{Owner: target.ID, Kind: TurnEventPeaceRejected, Text: fmt.Sprintf("You rejected the peace offer from %s; the war goes on", offerer.Name)})
	}
}

// clearStalePeaceOffers drops pending offers between empires that are no
// longer at war (or whose other side lost its record), so no leftover offer
// survives a war's end.
func (g *Game) clearStalePeaceOffers() {
	for _, player := range g.Players {
		if player == nil {
			continue
		}
		for i := range player.Contacts {
			contact := &player.Contacts[i]
			if !contact.PeaceOfferSent && !contact.PeaceOfferReceived {
				continue
			}
			other, err := g.getPlayer(contact.PlayerID)
			back := contactWith(other, player.ID)
			if err != nil || other == nil || other.Eliminated || player.Eliminated || back == nil || !contact.AtWar || !back.AtWar ||
				(contact.PeaceOfferSent && !back.PeaceOfferReceived) || (contact.PeaceOfferReceived && !back.PeaceOfferSent) {
				clearPeaceOffer(contact)
			}
		}
	}
}

// updateRelations recomputes Relation and RelationBreakdown on every contact
// from the current war/treaty state and recent battles.
func (g *Game) updateRelations() {
	for _, player := range g.Players {
		if player == nil {
			continue
		}
		for i := range player.Contacts {
			contact := &player.Contacts[i]
			battles := RecentBattlesBetween(g.BattleReports, player.ID, contact.PlayerID, g.CurrentTurn)
			contact.Relation, contact.RelationBreakdown = ComputeRelation(contact.AtWar, contact.PeaceTreaty, battles)
		}
	}
}

// validatePeaceOffersSymmetric rejects a pending peace offer that only one side
// records, an offer between empires not at war, or a contact that both sent
// and received an offer.
func validatePeaceOffersSymmetric(players []*Player) error {
	for _, p := range players {
		if p == nil {
			continue
		}
		for _, contact := range p.Contacts {
			if !contact.PeaceOfferSent && !contact.PeaceOfferReceived {
				continue
			}
			if contact.PeaceOfferSent && contact.PeaceOfferReceived {
				return fmt.Errorf("player %d both sent and received a peace offer with player %d", p.ID, contact.PlayerID)
			}
			if !contact.AtWar {
				return fmt.Errorf("player %d has a pending peace offer with player %d but is not at war", p.ID, contact.PlayerID)
			}
			back := contactWith(findPlayerByID(players, contact.PlayerID), p.ID)
			if back == nil || (contact.PeaceOfferSent && !back.PeaceOfferReceived) || (contact.PeaceOfferReceived && !back.PeaceOfferSent) {
				return fmt.Errorf("player %d has a pending peace offer with player %d, but not the other way round", p.ID, contact.PlayerID)
			}
		}
	}
	return nil
}
