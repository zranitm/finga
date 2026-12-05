package item

import "time"

// NoticeKind says what other services hear happened to an item.
type NoticeKind string

// The notice kinds.
const (
	NoticeGranted    NoticeKind = "granted"
	NoticeLooted     NoticeKind = "looted"
	NoticeDiscarded  NoticeKind = "discarded"
	NoticeHandedIn   NoticeKind = "handed_in"
	NoticeUsed       NoticeKind = "used"
	NoticeCollected  NoticeKind = "collected"
	NoticeSold       NoticeKind = "sold"
	NoticeMarketSold NoticeKind = "market_sold" // a listing sold: the seller hears, online or not
	NoticeEnhanced   NoticeKind = "enhanced"    // a forge try: the weapon after it, or as it was when it broke
)

// Notice tells other services about one item's change; it commits with the change.
type Notice struct {
	Kind       NoticeKind
	Item       Item
	Quantity   int   // this item's change, as its event's QuantityDelta
	Price      int64 // a market sale's price and its fee, for the seller's notice
	Fee        int64
	Cause      Cause
	OccurredAt time.Time
}
