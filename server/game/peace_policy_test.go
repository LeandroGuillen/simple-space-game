package game

import (
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
)

func TestAcceptPeacePolicy(t *testing.T) {
	cases := []struct {
		name   string
		in     PeacePolicyInput
		accept bool
	}{
		{"fewer colonies", PeacePolicyInput{MyColonies: 1, TheirColonies: 3, PostPeaceRelation: -30}, true},
		{"lost the last battle", PeacePolicyInput{MyColonies: 3, TheirColonies: 3, LostLastBattle: true, PostPeaceRelation: -30}, true},
		{"post-peace relation 0", PeacePolicyInput{MyColonies: 3, TheirColonies: 2, PostPeaceRelation: 0}, true},
		{"post-peace relation negative", PeacePolicyInput{MyColonies: 3, TheirColonies: 3, PostPeaceRelation: -10}, false},
		{"won this turn with more colonies", PeacePolicyInput{MyColonies: 4, TheirColonies: 2, WonBattleThisTurn: true, PostPeaceRelation: 0}, false},
		{"won this turn but fewer colonies", PeacePolicyInput{MyColonies: 1, TheirColonies: 2, WonBattleThisTurn: true, PostPeaceRelation: 0}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			accept, reason := AcceptPeace(tc.in)
			assert.Equal(t, tc.accept, accept)
			assert.NotEmpty(t, reason)
		})
	}
}

func TestPeacePolicyInputFromBattles(t *testing.T) {
	reports := []*BattleReport{
		{ID: 1, Turn: 1.0, Sides: []BattleSide{{OwnerID: 1}, {OwnerID: 2}}, WinnerOwnerID: 2},
		{ID: 2, Turn: 1.4, Sides: []BattleSide{{OwnerID: 1}, {OwnerID: 2}}, WinnerOwnerID: 1},
		{ID: 3, Turn: 1.4, Sides: []BattleSide{{OwnerID: 1}, {OwnerID: 3}}, WinnerOwnerID: 3},
	}
	in := PeacePolicyInputFor(1, 2, 1.4, 3, 2, reports)
	assert.True(t, in.WonBattleThisTurn)
	assert.False(t, in.LostLastBattle)
	assert.Equal(t, -10, in.PostPeaceRelation, "two battles in the last 5 turns, +10 treaty")
	accept, _ := AcceptPeace(in)
	assert.False(t, accept)

	in = PeacePolicyInputFor(2, 1, 1.4, 2, 3, reports)
	assert.True(t, in.LostLastBattle)
	accept, _ = AcceptPeace(in)
	assert.True(t, accept)

	// Battle 1 is 5 turns old at 1.5 and drops out of the window.
	assert.Equal(t, 1, RecentBattlesBetween(reports, 1, 2, 1.5))
}

func TestComputeRelationClamps(t *testing.T) {
	relation, breakdown := ComputeRelation(true, false, 2)
	assert.Equal(t, -60, relation)
	assert.Equal(t, RelationBreakdown{War: -40, RecentBattles: -20}, breakdown)
	relation, breakdown = ComputeRelation(false, true, 0)
	assert.Equal(t, 10, relation)
	assert.Equal(t, RelationBreakdown{PeaceTreaty: 10}, breakdown)
	relation, _ = ComputeRelation(true, false, 20)
	assert.Equal(t, RelationMin, relation)
	relation, _ = ComputeRelation(false, false, 0)
	assert.Zero(t, relation)
}
