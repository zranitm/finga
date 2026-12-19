package operation_test

import (
	"context"
	"testing"

	"finga/pkg/observability/operation"
)

func TestAContextServesTheOperationItWasGivenOrOther(t *testing.T) {
	if got := operation.Of(context.Background()); got != "other" {
		t.Errorf("a context with none serves %q, want other", got)
	}
	ctx := operation.With(context.Background(), "equip")
	if got := operation.Of(ctx); got != "equip" {
		t.Errorf("serves %q, want equip", got)
	}
	if got := operation.Of(operation.With(ctx, "take")); got != "take" {
		t.Errorf("the inner operation is %q, want take", got)
	}
}
