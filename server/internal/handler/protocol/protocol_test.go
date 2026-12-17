package protocol_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/protocol"
	"finga/pkg/wsconn"
)

// The golden files show every message as protojson; -update rewrites them after a deliberate change.
var update = flag.Bool("update", false, "rewrite testdata/contracts from the samples")

const contractsDir = "../../../testdata/contracts"

// bodies are the message names an envelope's oneof body carries, sorted.
func bodies(envelope proto.Message) []string {
	fields := envelope.ProtoReflect().Descriptor().Oneofs().ByName("body").Fields()
	out := make([]string, 0, fields.Len())
	for i := range fields.Len() {
		out = append(out, string(fields.Get(i).Message().Name()))
	}
	slices.Sort(out)
	return out
}

var (
	clientMessages = bodies(&clientv1.ClientMessage{})
	serverMessages = bodies(&clientv1.ServerMessage{})
)

// codecFor is the codec that writes m: the client's for its messages, the server's for the rest.
func codecFor(m wsconn.Message, f wsconn.Format) *wsconn.ProtoCodec {
	if slices.Contains(clientMessages, m.Type) {
		return protocol.ClientCodec(f)
	}
	return protocol.ServerCodec(f)
}

// readerFor decodes what codecFor wrote.
func readerFor(m wsconn.Message, f wsconn.Format) *wsconn.ProtoCodec {
	if slices.Contains(clientMessages, m.Type) {
		return protocol.ServerCodec(f)
	}
	return protocol.ClientCodec(f)
}

func TestGoldenFiles(t *testing.T) {
	samples := samples()
	seen := map[string]bool{}
	for _, m := range samples {
		if seen[m.Type] {
			t.Fatalf("two samples for %s", m.Type)
		}
		seen[m.Type] = true
	}
	for _, name := range slices.Concat(clientMessages, serverMessages) {
		if !seen[name] {
			t.Errorf("message %s has no sample, so no golden file", name)
		}
	}
	for _, m := range samples {
		t.Run(m.Type, func(t *testing.T) {
			encoded, err := codecFor(m, wsconn.JSON).Encode(m)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(contractsDir, m.Type+".json")
			if *update {
				var pretty bytes.Buffer
				if err := json.Indent(&pretty, encoded, "", "  "); err != nil {
					t.Fatal(err)
				}
				pretty.WriteByte('\n')
				if err := os.WriteFile(file, pretty.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			golden, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("%v; run with -update after a deliberate change", err)
			}
			decoded, err := readerFor(m, wsconn.JSON).Decode(golden)
			if err != nil {
				t.Fatalf("golden does not decode: %v", err)
			}
			same(t, decoded, m)
			if canon(t, encoded) != canon(t, golden) {
				t.Fatalf("re-encoded\n%s\ngolden\n%s", encoded, golden)
			}
		})
	}
	t.Run("every golden file is a message", func(t *testing.T) {
		files, err := filepath.Glob(filepath.Join(contractsDir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if name := strings.TrimSuffix(filepath.Base(f), ".json"); !seen[name] {
				t.Errorf("%s is no message", name)
			}
		}
		if len(files) != len(samples) {
			t.Errorf("%d golden files for %d samples", len(files), len(samples))
		}
	})
}

func TestEverySampleSurvivesTheBinaryFormat(t *testing.T) {
	for _, m := range samples() {
		b, err := codecFor(m, wsconn.Binary).Encode(m)
		if err != nil {
			t.Fatalf("%s: %v", m.Type, err)
		}
		decoded, err := readerFor(m, wsconn.Binary).Decode(b)
		if err != nil {
			t.Fatalf("%s: %v", m.Type, err)
		}
		same(t, decoded, m)
	}
}

func TestCatalogueCoversPage4(t *testing.T) {
	want := map[string][]string{
		"client": {
			"AbandonQuest",
			"AcceptQuest",
			"AddToWardrobe",
			"Attack",
			"Bosses",
			"Channels",
			"ChatSend",
			"ChooseTrait",
			"Enhance",
			"EnterPortal",
			"Equip",
			"HandInQuest",
			"Hello",
			"Input",
			"InventoryDiscard",
			"InventoryDiscardMany",
			"InventoryMove",
			"MarketBuy",
			"MarketCollect",
			"MarketList",
			"MarketMine",
			"MarketSearch",
			"MarketUnlist",
			"PartyInvite",
			"PartyKick",
			"PartyLeave",
			"PartyPromote",
			"PartyRespond",
			"Ping",
			"Promote",
			"PvpAnswer",
			"PvpForfeit",
			"PvpLeaveQueue",
			"PvpQueue",
			"ResetPoints",
			"SetLook",
			"ShopBuy",
			"ShopBuyBack",
			"ShopOpen",
			"ShopSell",
			"SpendPoints",
			"SpendSkillPoints",
			"SwitchChannel",
			"TakeLoot",
			"Talk",
			"Teleport",
			"TradeCancel",
			"TradeConfirm",
			"TradeInvite",
			"TradeLock",
			"TradeOffer",
			"TradeRespond",
			"Unequip",
			"UseItem",
			"UseSkill",
		},
		"server": {
			"AreaEntered",
			"ArenaBar",
			"AttackUsed",
			"ChatMessage",
			"Damage",
			"Delta",
			"Died",
			"Enhanced",
			"ExpGained",
			"Explored",
			"FieldBoss",
			"FieldBossGone",
			"InventoryChanged",
			"Kicked",
			"LevelUp",
			"Loot",
			"MapChange",
			"MarketSold",
			"MatchEnded",
			"MatchState",
			"MobAttacked",
			"NpcDialog",
			"PartyInvited",
			"PartySpots",
			"PartyState",
			"PiecesAdded",
			"Pong",
			"Promoted",
			"PvpOffer",
			"PvpOfferGone",
			"PvpQueued",
			"PvpUnqueued",
			"QuestChanged",
			"Respawned",
			"Response",
			"SkillUsed",
			"Snapshot",
			"StatsChanged",
			"TeleportCancelled",
			"TradeEnded",
			"TradeInvited",
			"TradeState",
			"WalletChanged",
			"WaypointFound",
			"Welcome",
		},
	}
	if got := clientMessages; !slices.Equal(got, want["client"]) {
		t.Errorf("client messages %v", got)
	}
	if got := serverMessages; !slices.Equal(got, want["server"]) {
		t.Errorf("server messages %v", got)
	}
}

func TestTheDebugFormatReadsLikeTheSchema(t *testing.T) {
	b, err := protocol.ServerCodec(wsconn.JSON).Encode(wsconn.Message{Tick: 81234, Data: &clientv1.Delta{AckSeq: 117}})
	if err != nil {
		t.Fatal(err)
	}
	if canon(t, b) != `{"delta":{"ack_seq":117},"tick":81234}` {
		t.Fatalf("encoded %s", b)
	}
}

const pinFile = "../../../testdata/protocol.pin"

// contractsHash is the SHA-256 of every golden file, by name and bytes in name order: it changes when any message does.
func contractsHash(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(contractsDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	sum := sha256.New()
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sum.Write([]byte(filepath.Base(f) + "\x00"))
		sum.Write(body)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// A message that changes meaning needs a new protocol.Version, which buf breaking can't see: the pin holds the version beside the hash of the golden files, so a change to a message fails here until the pin is rewritten, and its diff then shows whether the version moved with it.
func TestTheGoldenFilesAreTheOnesTheVersionWasPinnedAt(t *testing.T) {
	got := fmt.Sprintf("version %d\ncontracts %s\n", protocol.Version, contractsHash(t))
	if *update {
		if err := os.WriteFile(pinFile, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(pinFile)
	if err != nil {
		t.Fatalf("%v; run with -update to pin it", err)
	}
	if got != string(want) {
		t.Fatalf(
			"the golden files or protocol.Version changed since testdata/protocol.pin:\npinned\n%scurrent\n%s"+
				"if a message changed meaning (a field read differently, removed or made required), bump protocol.Version, with -update after; "+
				"if the change only adds, run with -update",
			want,
			got,
		)
	}
}

func TestTheServerPrefersBinary(t *testing.T) {
	sps := protocol.Subprotocols()
	if len(sps) != 2 || sps[0].Name != protocol.SubprotocolProto || !sps[0].Codec.Binary() ||
		sps[1].Name != protocol.SubprotocolJSON ||
		sps[1].Codec.Binary() {
		t.Fatalf("subprotocols %+v", sps)
	}
	if protocol.Version < 1 {
		t.Fatal("the protocol version starts at 1")
	}
}

func same(t *testing.T, got, want wsconn.Message) {
	t.Helper()
	if got.Type != want.Type || got.Seq != want.Seq || got.ReqID != want.ReqID || got.Tick != want.Tick ||
		!proto.Equal(got.Data.(proto.Message), want.Data.(proto.Message)) {
		t.Fatalf("decoded %+v\nwant %+v", got, want)
	}
}

func canon(t *testing.T, b []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %s", b)
	}
	out, _ := json.Marshal(v)
	return string(out)
}
