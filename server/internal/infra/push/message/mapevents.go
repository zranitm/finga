package message

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
)

var matchPhases = map[world.MatchPhase]clientv1.MatchPhase{
	world.PhasePrep:      clientv1.MatchPhase_MATCH_PHASE_PREP,
	world.PhaseCountdown: clientv1.MatchPhase_MATCH_PHASE_COUNTDOWN,
	world.PhaseFight:     clientv1.MatchPhase_MATCH_PHASE_FIGHT,
	world.PhaseBetween:   clientv1.MatchPhase_MATCH_PHASE_BETWEEN,
	world.PhaseResult:    clientv1.MatchPhase_MATCH_PHASE_RESULT,
}

var teleportCancels = map[world.TeleportCancel]clientv1.TeleportCancelReason{
	world.TeleportMoved: clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_MOVED,
	world.TeleportActed: clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_ACTED,
	world.TeleportHit:   clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_HIT,
	world.TeleportDied:  clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_DIED,
}

func arenaBar(p world.ArenaBar) *clientv1.ArenaBar { return &clientv1.ArenaBar{SkillBar: p.Bar} }

func bossGone(b world.FieldBossGone) *clientv1.FieldBossGone {
	return &clientv1.FieldBossGone{
		MobId:    uint32(b.Mob),
		Type:     b.Type,
		BackInMs: b.BackIn.Milliseconds(),
	} //nolint:gosec // mob IDs are small
}

func chat(p world.Chat) *clientv1.ChatMessage {
	return &clientv1.ChatMessage{
		Channel:    clientv1.ChatChannel_CHAT_CHANNEL_MAP,
		Sender:     p.Sender.String(),
		SenderName: p.SenderName,
		Text:       p.Text,
	}
}

func explored(p world.Explored) *clientv1.Explored {
	return &clientv1.Explored{
		Place:     p.Place,
		Cells:     p.Cells,
		Explored:  int32(p.Explored),
		Reachable: int32(p.Reachable),
	} //nolint:gosec // counts of cells
}

func fieldBoss(b world.FieldBoss) *clientv1.FieldBoss {
	return &clientv1.FieldBoss{MobId: uint32(b.Mob), Type: b.Type} //nolint:gosec // mob IDs are small
}

// matchState is a match as its fighters see it.
func matchState(st world.MatchState) *clientv1.MatchState {
	out := &clientv1.MatchState{
		Match:    st.Match.String(),
		Mode:     st.Mode,
		Phase:    matchPhases[st.Phase],
		Round:    int32(st.Round),                  //nolint:gosec // a few rounds
		EndsInMs: uint32(st.EndsIn.Milliseconds()), //nolint:gosec // minutes at most
	}
	if st.Battle {
		out.Score = []int32{int32(st.Score[0]), int32(st.Score[1])} //nolint:gosec // up to the goal
		for _, p := range st.Points {
			out.Points = append(
				out.Points,
				&clientv1.CapturePoint{Id: p.ID, Holder: int32(p.Holder), Progress: p.Progress, Contested: p.Contested},
			) //nolint:gosec // 0 to 2
		}
	} else {
		out.Wins = []int32{int32(st.Wins[0]), int32(st.Wins[1])} //nolint:gosec // a few rounds
	}
	for _, side := range st.Sides {
		s := &clientv1.MatchSide{}
		for _, f := range side {
			s.Fighters = append(
				s.Fighters,
				&clientv1.MatchFighter{
					Id:    f.ID.String(),
					Name:  f.Name,
					Class: f.Class.String(),
					Bot:   f.Bot,
					Away:  f.Away,
				},
			)
		}
		out.Sides = append(out.Sides, s)
	}
	return out
}

func partySpots(p world.PartySpots) *clientv1.PartySpots {
	spots := make([]*clientv1.PartySpot, len(p.Spots))
	for k, s := range p.Spots {
		spots[k] = &clientv1.PartySpot{CharacterId: s.ID.String(), X: float32(s.X), Z: float32(s.Z)}
	}
	return &clientv1.PartySpots{Spots: spots}
}

func teleport(p world.Teleport) *clientv1.MapChange {
	return &clientv1.MapChange{MapId: p.MapID, X: p.X, Y: p.Y, Z: p.Z, Yaw: p.Yaw}
}

func teleportCancelled(p world.TeleportCancelled) *clientv1.TeleportCancelled {
	return &clientv1.TeleportCancelled{Reason: teleportCancels[p.Reason]}
}

func waypointFound(p world.WaypointFound) *clientv1.WaypointFound {
	return &clientv1.WaypointFound{Waypoint: p.Waypoint}
}
