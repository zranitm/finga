package world

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
)

// BossList is each of a region's area bosses: up, or its time back.
func BossList(bosses []world.AreaBoss) *clientv1.BossList {
	out := &clientv1.BossList{}
	for _, b := range bosses {
		out.Bosses = append(out.Bosses, &clientv1.AreaBoss{Area: b.Area, Up: b.Up, BackInMs: b.BackIn.Milliseconds()})
	}
	return out
}

// ChannelList is a region's open channels and how full each is.
func ChannelList(c world.Channels) *clientv1.ChannelList {
	out := &clientv1.ChannelList{Cap: uint32(c.Cap)} //nolint:gosec // a cap is small
	for _, l := range c.Open {
		out.Channels = append(
			out.Channels,
			&clientv1.ChannelLoad{Channel: uint32(l.Channel), Players: uint32(l.Players)},
		) //nolint:gosec // small
	}
	return out
}
