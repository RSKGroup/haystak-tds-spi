// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
)

// Watcher is what a host gives a session so that a statement that writes can be stopped by the client: Watch starts listening for the client's cancel or a closed connection and answers a channel that closes when either comes, and the function that ends the listening.
type Watcher interface {
	Watch() (stopped <-chan struct{}, end func())
}

type watcherKey struct{}

// WithWatcher is ctx carrying the Watcher the statements of a batch write under.
func WithWatcher(ctx context.Context, w Watcher) context.Context {
	return context.WithValue(ctx, watcherKey{}, w)
}

// WatcherFrom is the Watcher ctx carries, or nil.
func WatcherFrom(ctx context.Context) Watcher {
	w, _ := ctx.Value(watcherKey{}).(Watcher)
	return w
}

// ErrClientStopped is the cause of the context a write runs under when the client canceled the statement or closed the connection.
var ErrClientStopped = errors.New("the client canceled the statement or closed the connection")

// whileWriting is the context a backend's write runs under: ctx that the client's cancel or a closed connection also cancels, and the function that ends the watch. Without a Watcher it is ctx itself, so a read and a write with no connection behind it run as before.
func whileWriting(ctx context.Context) (context.Context, func()) {
	w, ok := ctx.Value(watcherKey{}).(Watcher)
	if !ok {
		return ctx, func() {}
	}
	stopped, end := w.Watch()
	wctx, cancel := context.WithCancelCause(ctx)
	quit := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-stopped:
			cancel(ErrClientStopped)
		case <-quit:
		}
	}()
	return wctx, func() {
		close(quit)
		<-finished
		end()
		cancel(nil)
	}
}

type said interface{ Said(msg string) }

// tellWatcher hands the host the message of a write that failed, so that it can tell a client that canceled what the write had done.
func tellWatcher(ctx context.Context, err error) {
	if err == nil {
		return
	}
	if s, ok := WatcherFrom(ctx).(said); ok {
		s.Said(err.Error())
	}
}
