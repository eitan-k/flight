package pubsub

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestPublishWithSlowSubscriberDropsOldest(t *testing.T) {
	b := NewBroadcaster[int]()
	defer b.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fastA := b.Subscribe(ctx)
	fastB := b.Subscribe(ctx)
	slow := b.Subscribe(ctx)

	var fastALast atomic.Int64
	var fastBLast atomic.Int64
	fastDone := make(chan struct{}, 2)
	go func() {
		defer func() { fastDone <- struct{}{} }()
		for v := range fastA {
			fastALast.Store(int64(v))
		}
	}()
	go func() {
		defer func() { fastDone <- struct{}{} }()
		for v := range fastB {
			fastBLast.Store(int64(v))
		}
	}()

	var slowReads atomic.Int64
	slowDone := make(chan struct{})
	go func() {
		defer close(slowDone)
		for {
			_, ok := <-slow
			if !ok {
				return
			}
			slowReads.Add(1)
			time.Sleep(30 * time.Millisecond)
		}
	}()

	for i := 0; i < 600; i++ {
		b.Publish(i)
		time.Sleep(1 * time.Millisecond)
	}

	time.Sleep(150 * time.Millisecond)
	cancel()
	<-fastDone
	<-fastDone

	gotA := int(fastALast.Load())
	gotB := int(fastBLast.Load())
	if gotA < 580 {
		t.Fatalf("fastA lagged too much, last=%d", gotA)
	}
	if gotB < 580 {
		t.Fatalf("fastB lagged too much, last=%d", gotB)
	}
	if slowReads.Load() == 0 {
		t.Fatal("slow subscriber did not receive any values")
	}

	select {
	case <-slowDone:
	case <-time.After(1 * time.Second):
		t.Fatal("slow subscriber reader did not progress")
	}
}

func TestSlowSubscriberClosedAfterOverflowThreshold(t *testing.T) {
	b := NewBroadcaster[int]()
	defer b.Close()

	ctx := context.Background()
	ch := b.Subscribe(ctx)

	for i := 0; i < 230; i++ {
		b.Publish(i)
	}

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if b.subscriberCount() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if b.subscriberCount() != 0 {
		t.Fatalf("expected subscriber to be removed, remaining=%d", b.subscriberCount())
	}

	select {
	case _, ok := <-ch:
		if !ok {
			return
		}
		for {
			select {
			case _, ok = <-ch:
				if !ok {
					return
				}
			case <-time.After(500 * time.Millisecond):
				t.Fatal("timed out draining closed channel")
			}
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for channel close")
	}
}

func TestSubscribeContextCancelRemovesSubscriber(t *testing.T) {
	b := NewBroadcaster[int]()
	defer b.Close()

	base := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	_ = b.Subscribe(ctx)
	if b.subscriberCount() != 1 {
		t.Fatalf("expected 1 subscriber, got %d", b.subscriberCount())
	}

	cancel()
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if b.subscriberCount() == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if b.subscriberCount() != 0 {
		t.Fatalf("subscriber not removed after cancel, remaining=%d", b.subscriberCount())
	}

	time.Sleep(50 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > base+2 {
		t.Fatalf("goroutine count grew unexpectedly: base=%d after=%d", base, after)
	}
}
