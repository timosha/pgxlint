// Package errgroup is a test stub of golang.org/x/sync/errgroup
// providing only the API surface pgxlint tests need. It exists so
// analysistest fixtures type-check without a real x/sync dependency;
// the analyzer identifies the real API by import path and types.Info.
package errgroup

import "context"

// Group mirrors errgroup.Group.
type Group struct{}

// WithContext mirrors errgroup.WithContext.
func WithContext(ctx context.Context) (*Group, context.Context) {
	return &Group{}, ctx
}

// Go mirrors errgroup.Group.Go.
func (g *Group) Go(f func() error) {}

// Wait mirrors errgroup.Group.Wait.
func (g *Group) Wait() error { return nil }
