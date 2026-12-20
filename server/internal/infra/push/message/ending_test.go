package message

import (
	"strings"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
)

// A kick the handlers choose is Kicked with the reason, and the close is named for it in short.
func TestAKickIsNamedForItsReason(t *testing.T) {
	last, code, why := Kick(clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL)
	if k, ok := last.(*clientv1.Kicked); !ok || k.GetReason() != clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL ||
		code != wsconn.CloseKicked || why != strings.ToLower("OUTDATED_PROTOCOL") {
		t.Fatalf("kicked %v closed %d %q", last, code, why)
	}
}
