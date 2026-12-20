package item

import (
	"reflect"
	"testing"

	model "finga/internal/model/item"
	"finga/pkg/copytest"
)

// causes fill each request's cause with a valid one; causeTypes' own test maps the rest.
var causes = map[reflect.Type]any{
	reflect.TypeFor[CauseType]():       CauseDrop,
	reflect.TypeFor[model.CauseType](): model.CauseDrop,
}

// Each conversion of a request to what the use cases take carries every field, so one added on both sides and missed in between shows.
func TestEveryConversionKeepsEveryField(t *testing.T) {
	const keyCheck = "a valid key stands in for the fill, as checkKey refuses others"
	for name, diff := range map[string]func() []string{
		"Add's request": func() []string {
			match := copytest.Match{
				Skip:     map[string]string{"Key": keyCheck},
				Computed: map[string]string{"Key": keyCheck, "Cause.Quest": "only a hand-in's cause names a quest, which no Add sends"},
				Enums:    causes,
			}
			return match.Diff(func(r AddRequest) AddInput {
				r.Key = key
				in, err := r.input(false)
				if err != nil {
					t.Fatal(err)
				}
				return in
			})
		},
		"HandIn's request": func() []string {
			return (copytest.Match{}).Diff(func(r HandInRequest) HandInInput { return r.input() })
		},
		"MarketSearch's request": func() []string {
			match := copytest.Match{Computed: map[string]string{
				"Kinds":    "a kind is a string on the facade and a Kind in the module",
				"Sort":     "a sort is a string on the facade and a SortBy in the module",
				"PageSize": "the module sets the page's size from the market's rules",
			}}
			return match.Diff(func(r SearchRequest) model.Search { return r.model() })
		},
		"MarketSearch's listings": func() []string {
			skip := map[string]string{
				"Item":  "the item is destroyed or moved with the listing, and stays in the module",
				"Kind":  "what a browse filters on stays in the module",
				"Level": "as Kind", "Stars": "as Kind", "Class": "as Kind", "Name": "as Kind",
				"Buyer": "a seller hears of a sale by its notice",
			}
			return (copytest.Match{Skip: skip}).Diff(listingsOf)
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}
