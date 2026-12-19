// Package operation names what a context is serving, for the metrics observed under it; it imports no metrics library, so the use cases can name theirs.
package operation

import "context"

type key struct{}

// With is ctx serving name.
func With(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, key{}, name)
}

// Of is the operation ctx serves, or "other" outside one.
func Of(ctx context.Context) string {
	if name, ok := ctx.Value(key{}).(string); ok {
		return name
	}
	return "other"
}
