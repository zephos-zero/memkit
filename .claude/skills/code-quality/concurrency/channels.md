---
name: channels
description: "Channel sizing (0 or 1; anything larger is a guess), direction, who closes, select patterns, and chan struct{} for signals. Use when designing channel-based coordination, but check first whether a mutex is simpler (`don't reach for channels first`)."
phase: [implement]
category: code-quality/concurrency
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Channels

## Overview

A channel's buffer size is a design decision that encodes an assumption about your system's throughput. Almost every buffer larger than one is a guess — and a guess that silently converts backpressure into unbounded latency and memory growth.

## Channel Size: Zero or One

**Channels should be unbuffered, or have a buffer of exactly one.** Any other size requires a written justification.

```go
// ✅ Good - Unbuffered: a send blocks until a receiver is ready.
// This is a synchronization point, and it applies backpressure by construction.
ch := make(chan Item)

// ✅ Good - Size 1: the canonical "one result, possibly no receiver" case.
ch := make(chan Result, 1)

// ❌ Bad - Where did 100 come from? What happens at 101?
ch := make(chan Item, 100)
```

The problem with `make(chan Item, 100)` isn't the number — it's that nobody can tell you what happens when the producer is faster than the consumer. The buffer fills, the producer blocks anyway, and all you bought was 100 items of hidden latency and memory.

### The Legitimate Size-1 Case

A buffer of one lets a sender complete even when the receiver has walked away — which is exactly what prevents the most common goroutine leak in Go.

```go
// ✅ Good - The goroutine can always send and exit, even on timeout
func queryWithTimeout(ctx context.Context) (Result, error) {
    ch := make(chan Result, 1)  // ← the 1 is load-bearing

    go func() {
        ch <- expensiveQuery()  // never blocks: the buffer takes it
    }()

    select {
    case r := <-ch:
        return r, nil
    case <-ctx.Done():
        // We abandon the result, but the goroutine still finishes and exits.
        // With an unbuffered channel, it would block on the send forever.
        return Result{}, ctx.Err()
    }
}
```

### If You Truly Need a Bigger Buffer

Justify it in a comment, and be explicit about the overflow behavior.

```go
// ✅ Acceptable - The size is derived, not guessed, and overflow is defined.
//
// The buffer holds one batch so the flusher can drain while the producer
// fills the next. Sends block when full, which is the intended backpressure.
const batchSize = 256
ch := make(chan Event, batchSize)
```

## Direction Matters

Constrain channel parameters to the direction you actually use. The compiler then enforces the contract, and the signature documents the data flow.

```go
// ❌ Bad - Can this function send? Close it? The signature won't say.
func consume(ch chan Item)
func produce(ch chan Item)

// ✅ Good - Direction is part of the type
func consume(ch <-chan Item)   // receive-only: cannot send, cannot close
func produce(ch chan<- Item)   // send-only: cannot receive
```

A generator returns a receive-only channel, which makes it impossible for the caller to close it out from under the sender:

```go
// ✅ Good
func generate(ctx context.Context, items []Item) <-chan Item {
    ch := make(chan Item)
    go func() {
        defer close(ch)
        for _, it := range items {
            select {
            case ch <- it:
            case <-ctx.Done():
                return
            }
        }
    }()
    return ch  // callers can only receive
}
```

Note the `select` on the send: without it, this goroutine leaks if the consumer stops early.

## Closing

**The sender closes. Always. Exactly once.**

Closing is a signal that *no more values will be sent* — which only the sender can know. A receiver that closes races with in-flight sends, and a send on a closed channel panics.

```go
// ❌ Bad - The receiver closes; any send still in flight panics
func consume(ch chan Item) {
    for item := range ch {
        if item.Last {
            close(ch)  // panic waiting to happen
        }
    }
}

// ✅ Good - The sender closes, in a defer, so a panic still closes it
func produce(ch chan<- Item, items []Item) {
    defer close(ch)
    for _, it := range items {
        ch <- it
    }
}
```

### You Usually Don't Need to Close

Closing is only required to signal completion to a `range` or a `select`. A channel that's simply garbage-collected needs no close.

```go
// ✅ Fine - Nobody is ranging; no close needed
ch := make(chan Result, 1)
go func() { ch <- work() }()
r := <-ch
```

### Multiple Senders: Close a Separate Done Channel

With several senders, no single one can safely close. Coordinate with a `WaitGroup` and a closer goroutine.

```go
// ✅ Good - The senders finish; one closer closes
func fanIn(chans ...<-chan Item) <-chan Item {
    out := make(chan Item)

    var wg sync.WaitGroup
    for _, c := range chans {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for it := range c {
                out <- it
            }
        }()
    }

    go func() {
        wg.Wait()
        close(out)  // exactly one closer, after all senders are done
    }()

    return out
}
```

### Detecting a Closed Channel

```go
// The comma-ok form distinguishes "closed" from "zero value received"
v, ok := <-ch
if !ok {
    // channel is closed and drained
}

// range exits automatically on close
for v := range ch {
    ...
}
```

Receiving from a closed channel returns the zero value immediately, forever — which is why `ok` matters when the zero value is meaningful.

## `select` Patterns

### Always Have a Cancellation Case

Every blocking channel operation in a long-lived goroutine needs an escape hatch.

```go
// ❌ Bad - Unconditionally blocks; ignores shutdown
for item := range in {
    out <- process(item)
}

// ✅ Good - Both the receive and the send can be cancelled
for {
    select {
    case item, ok := <-in:
        if !ok {
            return nil
        }
        select {
        case out <- process(item):
        case <-ctx.Done():
            return ctx.Err()
        }
    case <-ctx.Done():
        return ctx.Err()
    }
}
```

### Non-Blocking Operations with `default`

```go
// ✅ Good - Drop the metric rather than block the hot path
select {
case metrics <- sample:
default:
    dropped.Add(1)  // the buffer is full; shedding load is the intent
}
```

`default` turns a blocking op into a non-blocking one. Use it when dropping work is genuinely better than waiting — metrics, best-effort notifications — and never as a way to "avoid deadlock" you don't understand.

### A `nil` Channel Blocks Forever

This is a feature: setting a channel to `nil` disables its case in a `select`.

```go
// ✅ Good - Disable each case as its source dries up
for a != nil || b != nil {
    select {
    case v, ok := <-a:
        if !ok {
            a = nil  // this case is now permanently blocked, i.e. disabled
            continue
        }
        handle(v)
    case v, ok := <-b:
        if !ok {
            b = nil
            continue
        }
        handle(v)
    }
}
```

Without the `nil` assignment, a closed channel would spin the loop at full speed, since a closed channel is always ready to receive.

### Empty `select` Blocks Forever

```go
select {}  // deadlocks the goroutine — occasionally what you want in main
```

## `chan struct{}` for Signals

When the value carries no information, say so with the type. `struct{}` is zero bytes.

```go
// ❌ Bad - What does true mean? What about false?
done := make(chan bool)

// ✅ Good - The signal is the event, not the value
done := make(chan struct{})
close(done)  // broadcasts to every receiver at once
```

Closing a `chan struct{}` is a broadcast: *every* waiting receiver unblocks. A send would only wake one.

## Don't Reach for Channels First

Channels are for transferring ownership and coordinating goroutines. For plain shared state, a mutex is simpler and faster.

```go
// ❌ Overwrought - A goroutine and a channel to guard an integer
type Counter struct {
    ch chan int
}

// ✅ Good - It's a counter
type Counter struct {
    mu sync.Mutex
    n  int
}

// ✅ Better - It's a counter
type Counter struct {
    n atomic.Int64
}
```

See [synchronization.md](synchronization.md).

## Checklist

- [ ] Every channel is size 0 or 1, or carries a comment justifying its size
- [ ] Result channels used with `select`+timeout are buffered (size 1)
- [ ] Channel parameters are direction-constrained (`<-chan` / `chan<-`)
- [ ] The sender closes, in a `defer`, exactly once
- [ ] Multiple senders coordinate close through a `WaitGroup` + closer goroutine
- [ ] No receiver ever closes a channel
- [ ] Blocking sends and receives in long-lived goroutines have a `ctx.Done()` case
- [ ] Signal channels are `chan struct{}`, closed to broadcast
- [ ] Shared state uses a mutex or atomic, not a channel

## Related

- [goroutine-lifecycle.md](goroutine-lifecycle.md) — ownership and shutdown
- [synchronization.md](synchronization.md) — mutexes, atomics, `WaitGroup`
- [context.md](context.md) — cancellation
