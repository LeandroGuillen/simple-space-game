package ai

import (
	"encoding/json"
	"testing"

	"ssg/model"

	"github.com/stretchr/testify/require"
)

// These tests build the snapshot and read the decision through JSON so they
// also compile against code that predates peace offers.

// peaceFixture: the AI (player 1) is at war with player 2. Both own one
// colony. battles are battle_reports JSON for the visible snapshot.
func peaceFixture(t *testing.T, contacts, battles string) *VisibleGame {
	t.Helper()
	s, p, _ := militaryFixture()
	p.Name = "AI"
	s.CurrentTurn = 3.0
	s.Players = append(s.Players, &model.Player{ID: 2, Name: "Rival"})
	setContactsJSON(t, p, contacts)
	require.NoError(t, json.Unmarshal([]byte(`{"battle_reports":`+battles+`}`), s))
	return s
}

// peaceOrders returns the decision's peace orders (order name -> target ids).
func peaceOrders(t *testing.T, d Decision) map[string][]uint {
	t.Helper()
	data, err := json.Marshal(d.Commands)
	require.NoError(t, err)
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw))
	out := map[string][]uint{}
	for _, key := range []string{"offer_peace", "accept_peace", "reject_peace"} {
		if raw[key] == nil {
			continue
		}
		var list []struct {
			PlayerID uint `json:"player_id"`
		}
		require.NoError(t, json.Unmarshal(raw[key], &list))
		for _, entry := range list {
			out[key] = append(out[key], entry.PlayerID)
		}
	}
	return out
}

const twoRecentDraws = `[
	{"id":1,"turn":3.0,"star_id":2,"sides":[{"owner_id":1},{"owner_id":2}],"draw":true},
	{"id":2,"turn":2.9,"star_id":2,"sides":[{"owner_id":1},{"owner_id":2}],"draw":true}
]`

func TestAIOffersPeaceWhenPolicyWouldAccept(t *testing.T) {
	s := peaceFixture(t, `[{"player_id":2,"at_war":true}]`, `[]`)
	d := SimplePolicy{}.Decide(s, 1)
	require.Equal(t, map[string][]uint{"offer_peace": {2}}, peaceOrders(t, d), "no battles: post-peace relation +10")
}

func TestAIDoesNotOfferPeaceWhenPolicyWouldReject(t *testing.T) {
	s := peaceFixture(t, `[{"player_id":2,"at_war":true}]`, twoRecentDraws)
	d := SimplePolicy{}.Decide(s, 1)
	require.Empty(t, peaceOrders(t, d), "two recent battles: post-peace relation -10")

	// It also does not offer when not at war, under a treaty, to an
	// eliminated empire, or while its own offer is pending.
	for _, contacts := range []string{
		`[{"player_id":2}]`,
		`[{"player_id":2,"peace_treaty":true}]`,
		`[{"player_id":2,"at_war":true,"peace_offer_sent":true}]`,
	} {
		s := peaceFixture(t, contacts, `[]`)
		require.Empty(t, peaceOrders(t, SimplePolicy{}.Decide(s, 1)), contacts)
	}
	s = peaceFixture(t, `[{"player_id":2,"at_war":true}]`, `[]`)
	s.Players[1].Eliminated = true
	require.Empty(t, peaceOrders(t, SimplePolicy{}.Decide(s, 1)))
}

func TestAIAnswersPendingPeaceOffer(t *testing.T) {
	s := peaceFixture(t, `[{"player_id":2,"at_war":true,"peace_offer_received":true}]`, `[]`)
	require.Equal(t, map[string][]uint{"accept_peace": {2}}, peaceOrders(t, SimplePolicy{}.Decide(s, 1)))

	s = peaceFixture(t, `[{"player_id":2,"at_war":true,"peace_offer_received":true}]`, twoRecentDraws)
	require.Equal(t, map[string][]uint{"reject_peace": {2}}, peaceOrders(t, SimplePolicy{}.Decide(s, 1)))
}
