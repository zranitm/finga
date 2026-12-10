// Package db stands in for sqlc's generated queries.
package db

import "context"

type Queries struct{}

func (*Queries) One(context.Context) error { return nil }

func (*Queries) Two(context.Context) error { return nil }
