package world

// Shop is what a shopkeeper within reach sells, in the order the shop lists it: potions, then gear.
type Shop struct {
	Items []ShopItem
}

// ShopItem is one thing a shop sells, at the price the item module charges.
type ShopItem struct {
	Template string
	Price    int64
}

// Sells reports whether the shop sells template.
func (s Shop) Sells(template string) bool {
	for _, it := range s.Items {
		if it.Template == template {
			return true
		}
	}
	return false
}
