package message

import (
	"strings"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// Ending is the last message and the close of a connection whose session ended: the three reasons the protocol has a Kicked for send it, and any other closes as internal with the reason's name, so the client reconnects.
func Ending(reason model.EndReason) (last proto.Message, code int, why string) {
	switch reason {
	case model.EndLoggedInElsewhere:
		return Kick(clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE)
	case model.EndSessionExpired:
		return Kick(clientv1.KickReason_KICK_REASON_SESSION_EXPIRED)
	case model.EndServerRestart:
		return Kick(clientv1.KickReason_KICK_REASON_SERVER_RESTART)
	default:
		return nil, wsconn.CloseInternal, string(reason)
	}
}

// Kick is the Kicked message with the reason, and the close that follows it, named for the reason in short, like logged_in_elsewhere.
func Kick(reason clientv1.KickReason) (last proto.Message, code int, why string) {
	return &clientv1.Kicked{Reason: reason},
		wsconn.CloseKicked,
		strings.ToLower(strings.TrimPrefix(reason.String(), "KICK_REASON_"))
}
