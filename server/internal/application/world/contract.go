package world

import (
	"maps"
	"slices"
	"time"

	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
)

// SkillUse is a press of a skill: the skill, its key's root (the skill itself on its own key), the yaw it aims along, the lock (zero for none), and a moving skill's way.
type SkillUse struct {
	Skill, Root string
	Aim         float32
	Target      EntityRef
	Way         sim.Way
}

// Presence is the character a command is for and the server connection it comes from; a command from an older connection is ignored.
type Presence struct {
	Character kernel.CharacterID
	Conn      string
	Seq       uint32 // the input the client had sent when it made the call, for a press that reads where the player stands; 0 for none
}

// Shop is what a shopkeeper sells, as the model has it.
type Shop = model.Shop

// ShopItem is one thing a shop sells at its price.
type ShopItem = model.ShopItem

// ShopSale is an item the character sold, which it may buy back.
type ShopSale = model.ShopSale

// ShopOpened is a visit to a shop: its stock and the character's buy-back list.
type ShopOpened = model.ShopOpened

// Channels are a region's open channels and how full each is, against the players a channel takes before the next opens.
type Channels struct {
	Open []ChannelLoad
	Cap  int
}

// ChannelLoad is a channel's number and its players, those on their way included.
type ChannelLoad struct {
	Channel int
	Players int
}

// AreaBoss is a region's hunting area's field boss: up, or beaten and back in BackIn.
type AreaBoss struct {
	Area   string
	Up     bool
	BackIn time.Duration
}

// View is the joining player's own character, as Join answers it.
type View struct {
	ID     kernel.CharacterID
	Name   string
	Class  kernel.Class
	Level  int
	Exp    int64
	Stats  gamedata.Stats // own: the class's starting stats plus the points
	HP     int
	MaxHP  int
	Energy int // as it joins; each frame's recipient entry carries it after
	MapID  string
	Sheet  Sheet
	// JoinSeq rises with each join, across restarts too, so the character's later login has the higher one.
	JoinSeq uint64
	Quests  map[string]Quest // the log the player joined with, by quest
	Timers  SkillTimers      // the cooldowns and buffs the player joined with, still running
	// Waypoints are the ids of those the character has found, in order.
	Waypoints []string
	// TickRateHz is the maps' ticks per second, which the client steps by.
	TickRateHz int
}

// The quest statuses, as the model counts them.
const (
	QuestActive QuestStatus = iota + 1
	QuestFinished
)

func viewOf(v model.View) View {
	out := View{
		ID: v.ID, Name: v.Name, Class: v.Class, Level: v.Level, Exp: v.Exp, Stats: v.Stats,
		HP: v.HP, MaxHP: v.MaxHP, Energy: v.Energy, MapID: v.MapID,
		Sheet: sheetOf(v.Sheet), JoinSeq: v.JoinSeq, Quests: make(map[string]Quest, len(v.Quests)),
		Timers: timersOf(v.Timers), Waypoints: slices.Sorted(maps.Keys(v.Waypoints)),
	}
	for id, q := range v.Quests {
		out.Quests[id] = questOf(q)
	}
	return out
}

// timersOf copies the model's timers.
func timersOf(t model.SkillTimers) SkillTimers {
	out := SkillTimers{Cooldowns: maps.Clone(t.Cooldowns), Buffs: make(map[string]BuffTimer, len(t.Buffs))}
	for skill, b := range t.Buffs {
		out.Buffs[skill] = BuffTimer(b)
	}
	return out
}

// sheetOf copies the skill points, traits and buffs, which the event outlives on its way to the server.
func sheetOf(s model.Sheet) Sheet {
	out := Sheet{Sheet: s.Sheet, Points: Points(s.Points), Skills: Skills{Points: maps.Clone(s.Skills.Points), Traits: maps.Clone(s.Skills.Traits), Unspent: s.Skills.Unspent}, AttackLengthTicks: s.AttackLengthTicks}
	for _, b := range s.Buffs {
		out.Buffs = append(out.Buffs, BuffView(b))
	}
	return out
}

// questOf copies the counts, which the map's tick goes on updating.
func questOf(q model.Quest) Quest {
	return Quest{Status: QuestStatus(q.Status), Progress: slices.Clone(q.Progress), TimesFinished: q.TimesFinished}
}

// TradeAct is one message of a player's about a trade.
type TradeAct = model.TradeAct

// TradeAsk is an item and a count a player asked to put up.
type TradeAsk = model.TradeAsk

// The kinds of message a player sends about a trade.
const (
	TradeInvite  = model.TradeInvite
	TradeRespond = model.TradeRespond
	TradeSet     = model.TradeSet
	TradeLock    = model.TradeLock
	TradeConfirm = model.TradeConfirm
	TradeCancel  = model.TradeCancel
)

// TradeEnd is why a trade ended.
type TradeEnd = model.TradeEnd

// TradeRefusal is whose problem a refused swap was, and what they lack.
type TradeRefusal = model.TradeRefusal

// TradeRefusalReason is what a refused swap's side lacks.
type TradeRefusalReason = model.TradeRefusalReason

// What a refused swap's side lacks.
const (
	RefusedEquipTabFull  = model.RefusedEquipTabFull
	RefusedUseTabFull    = model.RefusedUseTabFull
	RefusedEtcTabFull    = model.RefusedEtcTabFull
	RefusedNotEnoughGold = model.RefusedNotEnoughGold
)

// MarketSearch is a browse of the marketplace, as the model has it.
type MarketSearch = model.MarketSearch

// Listing is an item offered on the marketplace.
type Listing = model.Listing

// MarketMine is a seller's own listings and what waits at their Collect.
type MarketMine = model.MarketMine

// WaitingItem is an item at Collect.
type WaitingItem = model.WaitingItem

// AreaEntered tells the player they stepped into another of the region's areas, by its id, and of its field boss.
type AreaEntered = model.AreaEntered

// ArenaBar is the bar a match puts on its player at a countdown: from then, their skills go from its keys alone.
type ArenaBar = model.ArenaBar

// AttackUsed says a character's basic attack started, aimed along a yaw, lasting Length ticks, for drawing.
type AttackUsed = model.AttackUsed

// Build is a player's arena build: eight keys, "" for an empty one, the trait chosen for skills on it, and its revision, which counts its saves.
type Build = model.Build

// CapturePoint is a battle's point: its holder, 0 for none, and its progress from -1, side 1's, to 1, side 2's, held still while contested.
type CapturePoint = model.CapturePoint

// Chat is a map chat line.
type Chat = model.Chat

// Condition is one thing a promotion asks, met when Have reaches Need.
type Condition = model.Condition

// ConditionKind is what a promotion's condition counts.
type ConditionKind = model.ConditionKind

// Damage is one resolved hit, sent to everyone on the map.
type Damage = model.Damage

// Detached says a connection's character is on no map any more, as a failed transfer leaves it; the server joins it again.
type Detached = model.Detached

// Died says a character fell, to everyone on the map.
type Died = model.Died

// Enhanced is a forge try's outcome: the weapon, how it ended (succeeded, failed or broken), the levels before and after, and the chances and rolls that decided it.
type Enhanced = model.Enhanced

// EntityRef names a player or a mob in a combat event.
type EntityRef = model.EntityRef

// EquipSlot is one equip slot a change touched; Item is nil when it emptied.
type EquipSlot = model.EquipSlot

// ExpGained is EXP awarded to the player, after the award.
type ExpGained = model.ExpGained

// Explored is what the player has uncovered of the place below they entered, as it stands at the join.
type Explored = model.Explored

// FieldBoss is a map's field boss, up until it's beaten.
type FieldBoss = model.FieldBoss

// FieldBossGone says the field boss is beaten, and how long until it's back.
type FieldBossGone = model.FieldBossGone

// FighterResult is how a fighter did: a character, or a bot of Tier.
type FighterResult = model.FighterResult

// InventoryChanged tells the player which slots and equip slots a committed change touched, at the inventory's Revision.
type InventoryChanged = model.InventoryChanged

// LevelUp carries the player's new level, own stats, sheet with the new points, and restored HP; energy stays as it was.
type LevelUp = model.LevelUp

// Look is a player's five picks, each a piece id, "" keeping the class's own, at the count of its changes.
type Look = model.Look

// Loot tells a player what became of a pouch's items: their own taken or left, or a party member's taken.
type Loot = model.Loot

// LootItem is an item a Loot names.
type LootItem = model.LootItem

// LootKind is what became of a pouch's items.
type LootKind = model.LootKind

// MarketSold tells a seller a listing of theirs sold: what, for how much, the fee destroyed and their gold after.
type MarketSold = model.MarketSold

// MatchFighter is a fighter as the match lists them.
type MatchFighter = model.MatchFighter

// MatchPhase is where a match stands.
type MatchPhase = model.MatchPhase

// MatchResult is a match's outcome: Winner is 1 or 2, 0 for a draw.
type MatchResult = model.MatchResult

// MatchState is a match as its fighters see it, on entry and at each change.
type MatchState = model.MatchState

// MobAttacked says a mob's attack began its windup, an index into its type's attacks, turned to Yaw, for drawing.
type MobAttacked = model.MobAttacked

// MobPose is how a mob takes the blows that land on it.
type MobPose = model.MobPose

// MobView is a mob as everyone on the map sees it.
type MobView = model.MobView

// NpcDialog is what an NPC within reach offers the player.
type NpcDialog = model.NpcDialog

// OfferState is whether an offered quest can be taken.
type OfferState = model.OfferState

// PartySpot is a party member where they stand.
type PartySpot = model.PartySpot

// PartySpots is where the player's party members on the map stand that the player doesn't see; a member it doesn't list isn't here.
type PartySpots = model.PartySpots

// Pick is one item a take asks for.
type Pick = model.Pick

// PickAnswer is what a pick came to: taken when Err is nil, else refused with why.
type PickAnswer = model.PickAnswer

// PieceCause is what gave the account a piece.
type PieceCause = model.PieceCause

// PiecesAdded tells the player of wardrobe pieces new to their account, as Cause gave them.
type PiecesAdded = model.PiecesAdded

// PlayerView is a player as everyone on the map sees it.
type PlayerView = model.PlayerView

// PouchItem is an item in a pouch; ID is its own within the pouch.
type PouchItem = model.PouchItem

// PouchKind is what a pouch is.
type PouchKind = model.PouchKind

// PouchView is a pouch as its owner alone sees it, gone after GoneIn.
type PouchView = model.PouchView

// Pouches are the changes to a player's own pouches in a frame: those new or changed, and those gone.
type Pouches = model.Pouches

// Promoted is the player in its new class, as a level-up leaves it.
type Promoted = model.Promoted

// PromotionOffer is the class an NPC trains, and each condition of it.
type PromotionOffer = model.PromotionOffer

// QuestChange is what happened to a quest.
type QuestChange = model.QuestChange

// QuestChanged is one quest of the player's log after a change.
type QuestChanged = model.QuestChanged

// QuestOffer is a quest an NPC gives, and whether the player may take it.
type QuestOffer = model.QuestOffer

// QuestTurnIn is a quest the NPC takes back, and whether it is ready.
type QuestTurnIn = model.QuestTurnIn

// Recipient is a player a frame goes to: the parts they're sent, by index; AckSeq, the latest input applied for them; their energy as of then when it changed or they just joined; what they stopped seeing; and their own pouches that changed, which nobody else's frame carries.
type Recipient = model.Recipient

// Respawned says a character is back, to the map it left and to the character.
type Respawned = model.Respawned

// SkillUsed says a character used a skill at a stage, with an extra trait or its default, aimed along a yaw, for drawing; its damage comes as Damage.
type SkillUsed = model.SkillUsed

// Slot is one inventory slot a change touched; Item is nil when it emptied.
type Slot = model.Slot

// SlotItem is the item in a slot after the change.
type SlotItem = model.SlotItem

// Snapshot is the whole map, sent to a player on join.
type Snapshot = model.Snapshot

// StatsChanged is the player's HP after its gear, points, regen or a potion moved it.
type StatsChanged = model.StatsChanged

// StatusView is an abnormal status on a player or mob: its id and the tick it ends on, the latest of its kind's.
type StatusView = model.StatusView

// Teleport moves the player to another map, whose snapshot follows.
type Teleport = model.Teleport

// TeleportCancel is what ended a teleport channel early.
type TeleportCancel = model.TeleportCancel

// TeleportCancelled tells the player their teleport channel ended before it took them, and why.
type TeleportCancelled = model.TeleportCancelled

// TradeInvited tells a player another invited them to trade, until the tick it lapses.
type TradeInvited = model.TradeInvited

// Unmet is what an offered quest still asks for.
type Unmet = model.Unmet

// Unseen are the bodies a player stopped seeing, out of the cells round them though still on the map.
type Unseen = model.Unseen

// WalletChanged says the player's gold changed: the balance after, the change and what it was for.
type WalletChanged = model.WalletChanged

// WaypointFound tells the player they found a waypoint, by its id across every region.
type WaypointFound = model.WaypointFound

// TradeState is a trade as it stands, told to both players at every change; the inviter's side is first.
type TradeState = model.TradeState

// TradeEnded tells a player their trade is over, and why.
type TradeEnded = model.TradeEnded

// TradeSide is one side of a trade as both players see it.
type TradeSide = model.TradeSideView

// Sheet is what the character window shows: the stats with the equipment's and skills' shares, the points, and the basic attack's length in ticks; and the buffs running.
type Sheet = model.Sheet

// BuffView is a buff on the character: its skill, what's left of it, the points it was used with, and who used it, zero for the character's own.
type BuffView = model.BuffView

// Points are the stat points spent and unspent, and whether the free reset is used.
type Points = model.Points

// Skills are the skill points invested, by skill, those unspent, and each skill's chosen trait.
type Skills = model.Skills

// SkillTimers are when each skill's cooldown and buff end, by skill.
type SkillTimers = model.SkillTimers

// BuffTimer is when a buff ends, the points and trait it was used with, which give its bonus, a shield's pool left, and who used it.
type BuffTimer = model.BuffTimer

// Quest is one quest of a character's log: active with a count per objective, or finished; TimesFinished counts every completion.
type Quest = model.Quest

// QuestStatus is whether a quest is active or finished.
type QuestStatus = model.QuestStatus
