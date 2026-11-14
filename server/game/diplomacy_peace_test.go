package game

import (
	"encoding/json"
	"strings"
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests drive Offer/Accept/Reject Peace through the JSON contract
// (offer_peace, accept_peace, reject_peace orders; peace_offer_sent,
// peace_offer_received, relation and relation_breakdown on contacts) so they
// also compile against code that predates peace offers and fail there by
// behavior.

// ordersJSON builds Commands from a JSON object of order name -> target ids.
func ordersJSON(t *testing.T, orders map[string][]uint) Commands {
	t.Helper()
	raw := map[string]any{}
	for name, targets := range orders {
		list := []map[string]uint{}
		for _, target := range targets {
			list = append(list, map[string]uint{"player_id": target})
		}
		raw[name] = list
	}
	data, err := json.Marshal(raw)
	require.NoError(t, err)
	var cmds Commands
	require.NoError(t, json.Unmarshal(data, &cmds))
	return cmds
}

type peaceEvent struct {
	owner uint
	kind  string
}

// peaceEvents lists this turn's peace-related events (any kind starting with
// "peace").
func peaceEvents(g *Game) []peaceEvent {
	out := []peaceEvent{}
	for _, event := range g.TurnEvents {
		if strings.HasPrefix(event.Kind, "peace") {
			out = append(out, peaceEvent{event.Owner, event.Kind})
		}
	}
	return out
}

// oneEventText returns the text of owner's single event of the given kind.
func oneEventText(t *testing.T, g *Game, owner uint, kind string) string {
	t.Helper()
	texts := eventTexts(g, owner, kind)
	require.Len(t, texts, 1, "one %s event for player %d", kind, owner)
	return texts[0]
}

func eventTexts(g *Game, owner uint, kind string) []string {
	out := []string{}
	for _, event := range g.TurnEvents {
		if event.Owner == owner && event.Kind == kind {
			out = append(out, event.Text)
		}
	}
	return out
}

// warGame returns a game of n players where player 1 has met every other
// empire and is at war with each of them (declared before the current turn).
// Player 1 is human, the others are AI.
func warGame(t *testing.T, n uint) *Game {
	t.Helper()
	g := multiPlayerGame(t, n, 30)
	for id := uint(2); id <= n; id++ {
		meet(t, g, 1, id)
		goToWar(t, g, 1, id)
	}
	return g
}

// battleBetween records a past battle between a and b at the given stardate.
func battleBetween(g *Game, a, b uint, turn float64, winner uint) {
	g.BattleReports = append(g.BattleReports, &BattleReport{
		ID:            uint(len(g.BattleReports) + 1),
		Turn:          turn,
		Sides:         []BattleSide{{OwnerID: a}, {OwnerID: b}},
		WinnerOwnerID: winner,
		Draw:          winner == 0,
	})
}

func assertPeaceTreaty(t *testing.T, g *Game, a, b uint) {
	t.Helper()
	for _, pair := range [][2]uint{{a, b}, {b, a}} {
		contact := contactJSON(t, g, pair[0], pair[1])
		assert.Equal(t, true, contact["peace_treaty"], "peace treaty %d->%d", pair[0], pair[1])
		assert.Nil(t, contact["at_war"], "war cleared %d->%d", pair[0], pair[1])
		assert.Nil(t, contact["war_since"], "war_since cleared %d->%d", pair[0], pair[1])
		assert.Nil(t, contact["peace_offer_sent"])
		assert.Nil(t, contact["peace_offer_received"])
	}
}

func assertStillAtWar(t *testing.T, g *Game, a, b uint) {
	t.Helper()
	for _, pair := range [][2]uint{{a, b}, {b, a}} {
		contact := contactJSON(t, g, pair[0], pair[1])
		assert.Equal(t, true, contact["at_war"], "still at war %d->%d", pair[0], pair[1])
		assert.Nil(t, contact["peace_treaty"])
	}
}

func TestOfferPeaceToAIAcceptedMakesTreatyOnBothSides(t *testing.T) {
	g := warGame(t, 2)
	require.False(t, playerByID(t, g, 2).IsHuman)

	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})

	assertPeaceTreaty(t, g, 1, 2)
	assert.ElementsMatch(t, []peaceEvent{{1, "peace_treaty"}, {2, "peace_treaty"}}, peaceEvents(g))
	assert.Contains(t, oneEventText(t, g, 1, "peace_treaty"), playerByID(t, g, 2).Name)
	assert.Contains(t, oneEventText(t, g, 2, "peace_treaty"), playerByID(t, g, 1).Name)
	// Visible to both through their own views.
	assert.Equal(t, map[uint]bool{2: false}, warsJSON(t, visiblePlayer(t, g, 1, 1)))
	assert.Equal(t, map[uint]bool{1: false}, warsJSON(t, visiblePlayer(t, g, 2, 2)))

	// Slice 3's gate now applies: Invade is rejected under the treaty.
	assert.True(t, g.peaceTreatyBetween(1, 2))
}

func TestOfferPeaceToAIRejectedLeavesWar(t *testing.T) {
	g := warGame(t, 2)
	// Two recent battles: the post-peace relation would be 10-20 = -10 < 0,
	// colonies are equal and neither battle was lost by the AI.
	battleBetween(g, 1, 2, g.CurrentTurn, 0)
	battleBetween(g, 1, 2, g.CurrentTurn, 0)

	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})

	assertStillAtWar(t, g, 1, 2)
	assert.ElementsMatch(t, []peaceEvent{{1, "peace_rejected"}, {2, "peace_rejected"}}, peaceEvents(g))
	assert.Contains(t, oneEventText(t, g, 1, "peace_rejected"), "rejected your peace offer")
	assert.Nil(t, contactJSON(t, g, 1, 2)["peace_offer_sent"], "an AI answers at once: nothing stays pending")
}

func TestOfferPeaceToAIAcceptedWhenAILostLastBattle(t *testing.T) {
	g := warGame(t, 2)
	// Three recent battles (post-peace relation -20), but the AI lost the
	// last one.
	battleBetween(g, 1, 2, g.CurrentTurn, 0)
	battleBetween(g, 1, 2, g.CurrentTurn, 0)
	battleBetween(g, 1, 2, g.CurrentTurn, 1)

	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	assertPeaceTreaty(t, g, 1, 2)
}

func TestOfferPeaceRejectedAtSubmitWhenNotAtWar(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	meet(t, g, 1, 2)
	meet(t, g, 1, 3)
	signPeace(t, g, 1, 3)

	for _, target := range []uint{2, 3} {
		_, _, err := g.SubmitTurn(1, ordersJSON(t, map[string][]uint{"offer_peace": {target}}))
		require.Error(t, err, "offer peace to %d without a war", target)
	}
	_, _, err := g.SubmitTurn(1, ordersJSON(t, map[string][]uint{"accept_peace": {2}}))
	require.Error(t, err, "nothing to accept")
}

func humanWarGame(t *testing.T) *Game {
	t.Helper()
	g := warGame(t, 3)
	playerByID(t, g, 2).IsHuman = true
	meet(t, g, 2, 3)
	return g
}

func TestHumanPeaceOfferStaysPendingUntilAccepted(t *testing.T) {
	g := humanWarGame(t)

	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})

	assertStillAtWar(t, g, 1, 2)
	assert.Equal(t, true, contactJSON(t, g, 1, 2)["peace_offer_sent"])
	assert.Equal(t, true, contactJSON(t, g, 2, 1)["peace_offer_received"])
	assert.ElementsMatch(t, []peaceEvent{{1, "peace_offered"}, {2, "peace_offered"}}, peaceEvents(g))

	// Each side sees its own half; a third empire sees nothing of it.
	assert.Contains(t, mustJSON(t, visiblePlayer(t, g, 1, 1)), `"peace_offer_sent":true`)
	assert.Contains(t, mustJSON(t, visiblePlayer(t, g, 2, 2)), `"peace_offer_received":true`)
	for _, id := range []uint{1, 2, 3} {
		assert.NotContains(t, mustJSON(t, visiblePlayer(t, g, 3, id)), "peace_offer")
	}
	assert.NotContains(t, mustJSON(t, visiblePlayer(t, g, 1, 2)), "peace_offer", "rival contacts stay private")

	// Still pending after a turn without an answer; offering again is refused.
	submitAll(t, g, nil)
	assert.Equal(t, true, contactJSON(t, g, 2, 1)["peace_offer_received"])
	_, _, err := g.SubmitTurn(1, ordersJSON(t, map[string][]uint{"offer_peace": {2}}))
	require.Error(t, err, "an offer is already pending")
	_, _, err = g.SubmitTurn(2, ordersJSON(t, map[string][]uint{"offer_peace": {1}}))
	require.Error(t, err, "answer the pending offer instead")

	submitAll(t, g, map[uint]Commands{2: ordersJSON(t, map[string][]uint{"accept_peace": {1}})})
	assertPeaceTreaty(t, g, 1, 2)
	assert.ElementsMatch(t, []peaceEvent{{1, "peace_treaty"}, {2, "peace_treaty"}}, peaceEvents(g))
}

func TestHumanPeaceOfferRejected(t *testing.T) {
	g := humanWarGame(t)
	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})

	submitAll(t, g, map[uint]Commands{2: ordersJSON(t, map[string][]uint{"reject_peace": {1}})})
	assertStillAtWar(t, g, 1, 2)
	assert.Nil(t, contactJSON(t, g, 1, 2)["peace_offer_sent"])
	assert.Nil(t, contactJSON(t, g, 2, 1)["peace_offer_received"])
	assert.ElementsMatch(t, []peaceEvent{{1, "peace_rejected"}, {2, "peace_rejected"}}, peaceEvents(g))

	// The offer can be made again.
	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	assert.Equal(t, true, contactJSON(t, g, 2, 1)["peace_offer_received"])
}

func TestMutualHumanPeaceOffersSameTurnMakePeace(t *testing.T) {
	g := humanWarGame(t)
	submitAll(t, g, map[uint]Commands{
		1: ordersJSON(t, map[string][]uint{"offer_peace": {2}}),
		2: ordersJSON(t, map[string][]uint{"offer_peace": {1}}),
	})
	assertPeaceTreaty(t, g, 1, 2)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func TestSameTurnDeclaredWarBeatsPeaceOffer(t *testing.T) {
	// Not at war at the start of the turn: one side declares war while the
	// other offers peace (resolved directly, as if both orders were valid
	// when submitted). War wins and the offer is reported as withdrawn.
	g := multiPlayerGame(t, 2, 30)
	meet(t, g, 1, 2)
	subs := emptySubsFor(g)
	subs[1] = ordersJSON(t, map[string][]uint{"declare_war": {2}})
	subs[2] = ordersJSON(t, map[string][]uint{"offer_peace": {1}})

	require.NoError(t, g.AdvanceTurn(subs))
	assertStillAtWar(t, g, 1, 2)
	failed := eventTexts(g, 2, "peace_failed")
	require.Len(t, failed, 1)
	assert.Contains(t, failed[0], "war was declared this turn")
}

func TestSameTurnAutoDeclaredWarBeatsPeaceOffer(t *testing.T) {
	g, _ := gateGame(t, false)
	subs := emptySubsFor(g)
	subs[2] = ordersJSON(t, map[string][]uint{"offer_peace": {1}})

	require.NoError(t, g.AdvanceTurn(subs))
	require.NotEmpty(t, g.BattleReports, "the fight still happens")
	assertStillAtWar(t, g, 1, 2)
	failed := eventTexts(g, 2, "peace_failed")
	require.Len(t, failed, 1)
	assert.Contains(t, failed[0], "war was declared this turn")
}

func TestSameTurnFightAtWarHappensBeforePeace(t *testing.T) {
	// Already at war: the fight happens this turn, then the accepted offer
	// makes peace.
	g, _ := gateGame(t, false)
	goToWar(t, g, 1, 2)
	subs := emptySubsFor(g)
	subs[1] = ordersJSON(t, map[string][]uint{"offer_peace": {2}})

	require.NoError(t, g.AdvanceTurn(subs))
	require.Len(t, g.BattleReports, 1, "the fight happened while at war")
	assertPeaceTreaty(t, g, 1, 2)
}

func TestStalePeaceOrdersAreSkippedNotFatal(t *testing.T) {
	g := warGame(t, 3)
	turn := g.TurnsPlayed

	_, _, err := g.SubmitTurn(1, ordersJSON(t, map[string][]uint{"offer_peace": {2, 3}}))
	require.NoError(t, err, "both offers are valid at submit")
	// Player 2 is eliminated before the turn resolves.
	playerByID(t, g, 2).Eliminated = true
	_, _, err = g.SubmitTurn(3, Commands{})
	require.NoError(t, err, "a stale offer must not fail the turn")

	require.Equal(t, turn+1, g.TurnsPlayed, "the turn resolved")
	assertPeaceTreaty(t, g, 1, 3)
	failed := eventTexts(g, 1, "peace_failed")
	require.Len(t, failed, 1)
	assert.Contains(t, failed[0], playerByID(t, g, 2).Name)
	assert.Contains(t, failed[0], "could not be applied")
}

func TestStalePeaceAnswerIsSkippedNotFatal(t *testing.T) {
	// A leftover pending offer after the war ended (bypassing submit
	// validation, as if it was valid when submitted) is skipped and reported.
	g := humanWarGame(t)
	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	setContactFieldJSON(t, g, 1, 2, "at_war", false)
	setContactFieldJSON(t, g, 2, 1, "at_war", false)
	subs := emptySubsFor(g)
	subs[2] = ordersJSON(t, map[string][]uint{"accept_peace": {1}})
	subs[1] = ordersJSON(t, map[string][]uint{"offer_peace": {3}})

	require.NoError(t, g.AdvanceTurn(subs))
	require.Len(t, eventTexts(g, 2, "peace_failed"), 1)
	assert.Nil(t, contactJSON(t, g, 1, 2)["peace_treaty"])
	assert.Nil(t, contactJSON(t, g, 2, 1)["peace_offer_received"], "the leftover offer is cleared")
	assertPeaceTreaty(t, g, 1, 3)
}

func relationJSON(t *testing.T, g *Game, a, b uint) (float64, map[string]any) {
	t.Helper()
	contact := contactJSON(t, g, a, b)
	relation, _ := contact["relation"].(float64)
	breakdown, _ := contact["relation_breakdown"].(map[string]any)
	return relation, breakdown
}

func TestRelationsFollowWarBattlesAndTreaty(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	meet(t, g, 1, 2)
	meet(t, g, 1, 3)

	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"declare_war": {2}})})
	for _, pair := range [][2]uint{{1, 2}, {2, 1}} {
		relation, breakdown := relationJSON(t, g, pair[0], pair[1])
		assert.Equal(t, float64(-40), relation, "war is -40")
		assert.Equal(t, float64(-40), breakdown["war"])
	}
	relation, _ := relationJSON(t, g, 1, 3)
	assert.Zero(t, relation, "untouched contacts stay at 0")

	// Two battles this turn: -10 each.
	battleBetween(g, 1, 2, advanceStardate(g.CurrentTurn), 0)
	battleBetween(g, 1, 2, advanceStardate(g.CurrentTurn), 0)
	submitAll(t, g, nil)
	relation, breakdown := relationJSON(t, g, 1, 2)
	assert.Equal(t, float64(-60), relation)
	assert.Equal(t, float64(-20), breakdown["recent_battles"])

	// Many battles clamp at -100.
	for range 10 {
		battleBetween(g, 1, 2, advanceStardate(g.CurrentTurn), 0)
	}
	submitAll(t, g, nil)
	relation, _ = relationJSON(t, g, 2, 1)
	assert.Equal(t, float64(-100), relation)

	// Battles age out after 5 turns; peace adds +10. The AI (player 3) is
	// offered peace with player 1 at war and no battles.
	for range 5 {
		submitAll(t, g, nil)
	}
	relation, _ = relationJSON(t, g, 1, 2)
	assert.Equal(t, float64(-40), relation, "old battles no longer count")
	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	relation, breakdown = relationJSON(t, g, 1, 2)
	assert.Equal(t, float64(10), relation, "a peace treaty is +10")
	assert.Equal(t, float64(10), breakdown["peace_treaty"])
	assert.Nil(t, breakdown["war"])
}

func TestEliminationEndsTreatyAndPendingOffer(t *testing.T) {
	g := humanWarGame(t)
	submitAll(t, g, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	require.Equal(t, true, contactJSON(t, g, 2, 1)["peace_offer_received"])
	signPeace(t, g, 2, 3)

	// Player 2 loses every colony and colony ship and is eliminated.
	for _, star := range g.Galaxy.Stars {
		for _, planet := range star.Planets {
			if planet.Owner == 2 {
				planet.Owner = 0
				planet.Population = 0
			}
		}
	}
	kept := g.Fleets[:0]
	for _, f := range g.Fleets {
		if f.Owner != 2 {
			kept = append(kept, f)
		}
	}
	g.Fleets = kept
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.True(t, playerByID(t, g, 2).Eliminated)

	contact := contactJSON(t, g, 1, 2)
	assert.Nil(t, contact["at_war"])
	assert.Nil(t, contact["peace_offer_sent"], "the pending offer ends")
	assert.Nil(t, contactJSON(t, g, 3, 2)["peace_treaty"], "the treaty ends")
}

func TestOldSaveContactsHaveNoPendingOffersAndRelationZero(t *testing.T) {
	// A slice-3 save: war and treaty fields, no relation or peace offer.
	g := multiPlayerGame(t, 3, 30)
	meet(t, g, 1, 2)
	meet(t, g, 1, 3)
	goToWar(t, g, 1, 2)
	signPeace(t, g, 1, 3)
	data, err := g.MarshalSave()
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(data, &raw))
	for _, p := range raw["players"].([]any) {
		contacts, _ := p.(map[string]any)["contacts"].([]any)
		for _, c := range contacts {
			for _, key := range []string{"relation", "relation_breakdown", "peace_offer_sent", "peace_offer_received", "peace_offer_turn"} {
				delete(c.(map[string]any), key)
			}
		}
	}
	data, err = json.Marshal(raw)
	require.NoError(t, err)

	loaded, err := loadSave(t, data)
	require.NoError(t, err)
	for _, pair := range [][2]uint{{1, 2}, {2, 1}, {1, 3}, {3, 1}} {
		contact := contactJSON(t, loaded, pair[0], pair[1])
		assert.Nil(t, contact["relation"], "relation 0")
		assert.Nil(t, contact["peace_offer_sent"])
		assert.Nil(t, contact["peace_offer_received"])
	}
	// And the game plays on: player 1 offers the AI peace.
	submitAll(t, loaded, map[uint]Commands{1: ordersJSON(t, map[string][]uint{"offer_peace": {2}})})
	assertPeaceTreaty(t, loaded, 1, 2)
}

func TestLoadRejectsOneSidedOrWarlessPeaceOffer(t *testing.T) {
	build := func(edit func(p1, p2 map[string]any)) []byte {
		data := saveWithWar(t)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(data, &raw))
		players := raw["players"].([]any)
		p1 := players[0].(map[string]any)["contacts"].([]any)[0].(map[string]any)
		p2 := players[1].(map[string]any)["contacts"].([]any)[0].(map[string]any)
		edit(p1, p2)
		data, err := json.Marshal(raw)
		require.NoError(t, err)
		return data
	}
	_, err := loadSave(t, build(func(p1, p2 map[string]any) {
		p1["peace_offer_sent"] = true
		p2["peace_offer_received"] = true
	}))
	require.NoError(t, err, "a symmetric pending offer at war loads")

	_, err = loadSave(t, build(func(p1, p2 map[string]any) { p1["peace_offer_sent"] = true }))
	require.ErrorContains(t, err, "peace offer")

	_, err = loadSave(t, build(func(p1, p2 map[string]any) {
		p1["peace_offer_sent"] = true
		p2["peace_offer_received"] = true
		delete(p1, "at_war")
		delete(p2, "at_war")
	}))
	require.ErrorContains(t, err, "peace offer")
}

func TestAIPeaceOfferToHumanIsPendingAndToAIAnsweredAtOnce(t *testing.T) {
	g := warGame(t, 3)
	meet(t, g, 2, 3)
	goToWar(t, g, 2, 3)
	require.True(t, playerByID(t, g, 1).IsHuman)

	submitAll(t, g, map[uint]Commands{
		2: ordersJSON(t, map[string][]uint{"offer_peace": {1}}),
		3: ordersJSON(t, map[string][]uint{"offer_peace": {2}}),
	})
	assertStillAtWar(t, g, 1, 2)
	assert.Equal(t, true, contactJSON(t, g, 1, 2)["peace_offer_received"], "the human answers later")
	assertPeaceTreaty(t, g, 2, 3)
}
