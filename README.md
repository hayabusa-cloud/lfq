# lfq

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/lfq.svg)](https://pkg.go.dev/code.hybscloud.com/lfq)
[![Benchmarks](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/lfq/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/lfq)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Lock-free and wait-free FIFO queue implementations for Go.

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

## Overview

`lfq` provides bounded FIFO queues for goroutines that produce and consume values at different rates. When a queue runs out of space, `Enqueue` returns `ErrWouldBlock`. The producer keeps the value and can do other work before retrying.

In a single-producer, single-consumer (SPSC) queue with two slots, `1` and `2` fill the queue. The first attempt to enqueue `3` returns `ErrWouldBlock`. Once the consumer takes `1`, the producer retries with the same value.

```go
q := lfq.NewSPSC[int](2)
q.Enqueue(new(1))
q.Enqueue(new(2))

pending := 3
if err := q.Enqueue(&pending); lfq.IsWouldBlock(err) {
	fmt.Println("pending", pending)  // pending 3
	fmt.Println(q.Dequeue())         // 1 <nil>
	fmt.Println(q.Enqueue(&pending)) // <nil>
}

fmt.Println(q.Dequeue()) // 2 <nil>
fmt.Println(q.Dequeue()) // 3 <nil>
v, err := q.Dequeue()
fmt.Println(v, lfq.IsWouldBlock(err)) // 0 true
```

The consumer gets `2` and `3` in order. The final `Dequeue` returns `0` with `ErrWouldBlock`. Since `0` can also be a queued value, check the error first.

### Progress Guarantees

- A **wait-free** call finishes in a finite number of its caller’s own steps, even if every other caller pauses.
- A **lock-free** queue guarantees that some call finishes as long as callers keep taking steps in queue operations. An individual call may starve.

A call that returns `ErrWouldBlock` has completed without transferring an item.

## Installation

With Go 1.27 or later, run the following command from your module directory.

```bash
go get code.hybscloud.com/lfq
```

Use [Atomix Go](#compiler-requirement) for production builds and benchmarks. CI also checks correctness with standard Go.

## Queue Types

In `lfq`, each queue name starts with the number of producers (`SP` for one, `MP` for several), followed by the number of consumers (`SC` for one, `MC` for several).

### Choosing a queue

Count the goroutines that call `Enqueue` and those that call `Dequeue`. These typed queues let consumers take items while producers are still sending. The constructor returns a pointer to the concrete queue. The builder selects the same implementation and returns `lfq.Queue[T]`.

| Producers | Consumers | Constructor | Builder |
|---|---|---|---|
| One | One | `lfq.NewSPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().SingleConsumer())` |
| Several | One | `lfq.NewMPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleConsumer())` |
| One | Several | `lfq.NewSPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().Compact())` |
| Several | Several | `lfq.NewMPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).Compact())` |

For `MPSC`, choose a capacity at least as large as the maximum number of overlapping `Enqueue` calls, including paused calls. For a strict limit on the number of queued items, use `lfq.NewMPSCSeq[T](n)` or add `Compact()` to the single-consumer builder.

With multiple consumers, `Compact()` selects `SPMCSeq` or `MPMCSeq` for live polling. The defaults, `SPMC` and `MPMC`, require [one batch on a fresh queue](#one-batch-on-a-fresh-queue). The [concurrent examples](example_concurrent_test.go) show how to distribute jobs with `SPMCSeq` and connect pipeline stages with `SPSC`.

### Queue implementations

Start with a fresh [builder](options.go), `b := lfq.New(n)`. If the column starts with `SP`, call `b.SingleProducer()`. If it ends in `SC`, call `b.SingleConsumer()`. Then use the expression in the chosen row. Each setting, including `Compact()`, modifies `b` in place.

| Representation | SPSC | MPSC | SPMC | MPMC | Builder |
|---|---|---|---|---|---|
| Typed | `SPSC[T]` | `MPSC[T]` | `SPMC[T]`† | `MPMC[T]`† | `lfq.Build[T](b)` |
| Typed sequence | — | `MPSCSeq[T]` | `SPMCSeq[T]` | `MPMCSeq[T]` | `lfq.Build[T](b.Compact())` |
| Indirect | `SPSCIndirect` | `MPSCIndirect` | `SPMCIndirect`† | `MPMCIndirect` | `b.BuildIndirect()` |
| Compact indirect | — | `MPSCCompactIndirect` | `SPMCCompactIndirect` | `MPMCCompactIndirect` | `b.Compact().BuildIndirect()` |
| Indirect sequence | — | `MPSCIndirectSeq` | `SPMCIndirectSeq` | `MPMCIndirectSeq` | Direct constructor only |
| Pointer | `SPSCPtr` | `MPSCPtr` | `SPMCPtr`† | `MPMCPtr` | `b.BuildPtr()` |
| Pointer sequence | — | `MPSCPtrSeq` | `SPMCPtrSeq` | `MPMCPtrSeq` | `b.Compact().BuildPtr()` |

† When sharing a marked queue, use a [fresh queue for each batch](#one-batch-on-a-fresh-queue) of at most `Cap()` items. Wait for all producers to finish, call `Drain`, then let one consumer dequeue the batch.

`Compact()` leaves SPSC unchanged. For other configurations, `b.Compact().BuildIndirect()` selects a compact queue with [handle restrictions](#handles-and-pointers). To use a sequence queue with repeated or full-width `uintptr` handles, call `NewMPSCIndirectSeq`, `NewSPMCIndirectSeq` or `NewMPMCIndirectSeq` directly.

## Operations

`Enqueue` returns `nil` when the queue accepts the item. A successful `Dequeue` returns the next item and `nil`. The [queue interface](types.go) determines what the consumer receives.

| Interface | Producer call | Consumer receives |
|---|---|---|
| `Queue[T]` | `q.Enqueue(&v)` | A copy of `v` by assignment |
| `QueueIndirect` | `q.Enqueue(idx)` | A `uintptr` handle, such as a pool index |
| `QueuePtr` | `q.Enqueue(ptr)` | The same `unsafe.Pointer` |

Either operation can return `lfq.ErrWouldBlock`, the same signal as `iox.ErrWouldBlock`. If `Enqueue` returns it, keep the item. If `Dequeue` returns it, ignore the zero value and try again later.

### When the next slot is busy

In a two-slot [`MPMCSeq[int]`](mpmc_seq.go) queue, a caller first claims a position, then publishes the value or releases the slot. Another caller can finish work on the second slot while the first is still busy.

| Initial contents | Overlapping calls | What the next caller sees |
|---|---|---|
| Empty | A producer reserves slot 0 for `10` and pauses. Another publishes `11` in slot 1. | `Dequeue` returns `ErrWouldBlock`. Once the first producer publishes, the consumer can take `10` and then `11`. |
| `10`, `11` | A consumer claims slot 0 and pauses. Another takes `11` and releases slot 1. | `Enqueue` returns `ErrWouldBlock`. The producer can retry when the first consumer releases slot 0. |

The default MPSC queues and `MPSCSeq[T]` can also return `ErrWouldBlock` from `Dequeue` while a producer is publishing a value. On `SPMCSeq[T]`, `Enqueue` can return the same signal while a consumer is releasing a slot. A single poll cannot tell you whether production has ended.

### Limiting retries

An event loop can service other work before retrying. A synchronous producer can use `iox.Backoff` if the consumer can run independently.

In `func offer(q lfq.Producer[int], item int, attempts int) bool`, the limit includes the first attempt. A limit of zero returns `false` immediately.

```go
var backoff iox.Backoff
for attempt := range attempts {
	if attempt > 0 {
		backoff.Wait()
	}
	if q.Enqueue(&item) == nil {
		return true
	}
}
return false
```

If `offer` returns `false`, the caller still has the item. When reusing a backoff across items, call `Reset` after each success.

### Aggregating events as they arrive

Three sources each send the readings `1`, `2` and `3` to one consumer. Each source has at most one `Enqueue` in progress. `NewMPSC` rounds the requested capacity of three up to four, enough for all three producers to enqueue concurrently.

```go
type Event struct {
	Source int
	Value  int
}

const sources = 3
const readings = 3

q := lfq.NewMPSC[Event](sources)
var wg sync.WaitGroup
for source := range sources {
	wg.Go(func() {
		var backoff iox.Backoff
		for i := 1; i <= readings; i++ {
			ev := Event{Source: source, Value: i}
			for lfq.IsWouldBlock(q.Enqueue(&ev)) {
				backoff.Wait()
			}
			backoff.Reset()
		}
	})
}

var backoff iox.Backoff
var totals [sources]int
var count int
for count < sources*readings {
	ev, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		backoff.Wait()
		continue
	}
	backoff.Reset()
	totals[ev.Source] += ev.Value
	count++
}
wg.Wait()
fmt.Println(totals) // [6 6 6]
```

Only the consumer updates `totals`. It counts nine successful dequeues, leaving the count and totals unchanged on `ErrWouldBlock`. Calling `wg.Wait()` before the first dequeue could leave the producers waiting for space.

For a stream of unknown length, keep consuming while a separate goroutine waits for the producers to finish and signals completion. After that signal, keep calling `Dequeue` until it returns `ErrWouldBlock`. The last item may have arrived after the previous poll.

### One batch on a fresh queue

When sharing `SPMC[T]`, `MPMC[T]`, `SPMCIndirect` or `SPMCPtr`, start with a fresh queue and enqueue at most `Cap()` items. Wait for every producer’s final `Enqueue` to return. Call `Drain` **before the first dequeue**, then let one consumer continue until `ErrWouldBlock`.

The `lfq.Queue[T]` interface returned by `lfq.Build[T]` has no `Drain` method. Using `lfq.NewMPMC[string](4)` gives the consumer a `*lfq.MPMC[string]` so it can call `q.Drain()` directly.

```go
q := lfq.NewMPMC[string](4)
var wg sync.WaitGroup
for id := range 3 {
	wg.Go(func() {
		msg := fmt.Sprintf("msg from producer %d", id)
		if err := q.Enqueue(&msg); err != nil {
			fmt.Println(err)
		}
	})
}

wg.Wait()
q.Drain()
for {
	msg, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		break
	}
	fmt.Println(msg)
}
```

All three messages fit in the queue, so `wg.Wait()` can finish before the first dequeue. The order depends on how the producers run. `Drain` disables the dequeue threshold. Each `Dequeue` removes one message.

Under the [`Drainer` contract](types.go), `Drain` is a hint for the default MPSC queues and a no-op for `MPMCIndirect` and `MPMCPtr`.

## Buffer ownership

A successful dequeue frees a queue slot. The consumer may still be reading the buffer.

### What the queue copies

A successful `Enqueue(&msg)` copies `msg` by assignment. The producer can immediately reassign `msg`. For a slice, each copy has its own length and capacity, but both refer to the same backing array.

```go
q := lfq.NewSPSC[[]byte](2)
buf := []byte("go")
msg := buf
fmt.Println(q.Enqueue(&msg)) // <nil>

msg = msg[:1]
received, err := q.Dequeue()
fmt.Println(string(msg), string(received), err) // g go <nil>

received[0] = 'G'
fmt.Println(string(buf)) // Go
```

Shortening `msg` leaves `received` at length two. Writing through `received` changes `buf` from `go` to `Go`. **Wait until the consumer finishes using the buffer before overwriting it.** A [second queue](#returning-a-buffer-to-the-pool) can signal when the buffer is available again.

### Handles and pointers

For one producer and several consumers polling concurrently, use `NewSPMCIndirectSeq` for handles or `NewSPMCPtrSeq` for pointers.

- **Handles.** Outside SPSC, `Compact().BuildIndirect()` accepts 63-bit handles, including zero. With multiple consumers, keep handles distinct as long as any consumer could still observe them, including a paused consumer.
- **Pointers.** After a successful enqueue, leave the object to the consumer. Packed queues store the address bits. Keep a typed reference to each Go object and ensure its address stays stable through the handoff. The [pointer example](example_test.go) uses `runtime.Pinner` to pin an array.

### Returning a buffer to the pool

The [buffer pool example](example_test.go) uses two queues of indices. The producer takes an index from `free`, fills the buffer and sends the index to `ready`. The consumer returns it to `free` after the last read. Here the two roles take turns so you can see exactly when index `0` becomes available again.

```go
var pool [2][5]byte
free := lfq.NewSPSCIndirect(len(pool))
ready := lfq.NewSPSCIndirect(len(pool))
for i := range pool {
	free.Enqueue(uintptr(i))
}

for _, word := range []string{"hello", "world"} {
	idx, _ := free.Dequeue()
	copy(pool[idx][:], word)
	ready.Enqueue(idx)
}

idx, _ := ready.Dequeue()
_, err := free.Dequeue()
fmt.Println(lfq.IsWouldBlock(err)) // true
fmt.Println(string(pool[idx][:]))  // hello
free.Enqueue(idx)

reused, _ := free.Dequeue()
fmt.Println(reused) // 0
copy(pool[reused][:], "again")
ready.Enqueue(reused)

for range 2 {
	idx, _ := ready.Dequeue()
	fmt.Println(string(pool[idx][:]))
	free.Enqueue(idx)
}
```

Taking the index for `hello` from `ready` leaves `free` empty. Once the consumer returns index `0`, the producer can overwrite `hello` with `again`. The last two reads print `world` and `again` in that order.

Each queue can hold the entire pool. Returning each index exactly once guarantees space for every return. When the producer and consumer run concurrently, check for `ErrWouldBlock` before using a dequeued index. Zero is a valid index.

## Capacity and algorithms

Constructors panic for capacities below two and round the requested capacity up to a power of two. A request for 1,000 gives `Cap() == 1024`. There is no `Len` method. Use the result of each operation to decide whether the transfer succeeded.

- **SPSC** uses a Lamport ring (1977) with `n` slots for capacity `n`. The producer advances the tail after writing the value. The consumer advances the head after reading and clearing the typed slot. Each refreshes its cached copy of the other cursor at most once per call. Both operations are wait-free. Retire a typed SPSC queue before its 64-bit cursors wrap.
- **Default MPSC** uses fetch-and-add (FAA) to reserve positions. For `MPSC[T]`, `MPSCIndirect` and `MPSCPtr`, at most `Cap()` calls to `Enqueue` may overlap, including paused calls. With `P` overlapping producers, the queue can temporarily accept up to `P-1` extra items.
- **FAA rings** use `2n` physical slots for all default queues except SPSC. The typed `MPMC` and `SPMC` rings use cycle tags derived from Nikolaev’s Scalable Circular Queue (SCQ, 2019).
- **Compact mode** uses compare-and-swap (CAS) and `n` slots outside SPSC. The size of each slot depends on the payload and metadata. `Compact()` leaves SPSC unchanged.

`MPMCIndirect` and `MPMCPtr` publish the value and slot generation together with a 128-bit CAS. If one producer pauses after claiming a ticket, another can publish at that position. Overlapping producers can exceed their nominal capacity.

The [queue models](spec/README.md) describe the schedules and bounds they check.

### Ring storage

With a requested capacity of 1,000, all three queues below report the same `Cap()`. The sizes of their backing arrays exclude the queue object and allocator overhead.

| Queue | Physical slots | Bytes per slot | Array size |
|---|---|---|---|
| [`SPSC[int64]`](spsc.go) | 1,024 | 8 | 8 KiB |
| [`MPSC[int64]`](mpsc.go) | 2,048 | 72 | 144 KiB |
| [`MPSCSeq[int64]`](mpsc_seq.go) | 1,024 | 72 | 72 KiB |

`SPSC[int64]` stores the values directly. Each slot in the two MPSC queues also contains an 8-byte tag and 56 bytes of padding. For other element types, account for the size and alignment of `T`.

## Building and testing

### Compiler Requirement

The [Atomix Go compiler](https://github.com/hayabusa-cloud/go) inlines `atomix` operations. On Linux amd64, Linux arm64 and macOS arm64, run these commands from the `lfq` repository to install the compiler, build the package and run the tests.

```bash
make install-compiler
make build
make test
```

To build the compiler from source, use `make install-compiler-source`. Both targets default to the latest published Go 1.27.x Atomix compiler. Export `COMPILER_TAG` to select a specific release. Release discovery uses `jq` and can authenticate to GitHub with `GH_TOKEN`. Source builds use the latest stock Go 1.27.x on `PATH`.

For a manual installation, download the archive for your platform from the [compiler releases](https://github.com/hayabusa-cloud/go/releases). Verify it against `SHA256SUMS` from the same release and place the extracted `go` directory at `$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}`.

To build your application, run the compiler from your module directory.

```bash
# Build an application that uses lfq
compiler="$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}"
GOTOOLCHAIN=local GOROOT="$compiler" "$compiler/bin/go" build ./...
```

### Race Detection

Run `go test -run '^Example' -v .` to check the examples or `go test ./...` for the full suite. `go test -race ./...` includes the sequential examples, excludes [concurrent examples](example_concurrent_test.go) and skips some concurrent tests. The detector cannot observe all synchronization in Atomix assembly.

## Benchmarks

CI runs `make bench-ci` on native Linux amd64 and arm64 with the Atomix compiler and `GOMAXPROCS=2`. Each Actions summary shows the median of ten samples for session handoff and retry, an enqueue/dequeue pair on each of the four default indirect queues, and `SPMCIndirectSeq` with concurrent consumers. The workflow artifacts contain the raw samples.

`Handoff` transfers one value between two goroutines through the four-slot SPSC data queue used by `sess` or a buffered Go channel of the same capacity. Both use `iox.Backoff` on a full or empty queue. `ns/op` includes that wait time, and `waits/op` counts waits on both sides per delivered value.

`FullRetry` measures a failed enqueue on a full queue, one dequeue, and a successful retry in a single goroutine. Run `make bench-session` for the session cases or `make bench` for the full suite.

On amd64 and arm64, the following benchmarks compare `SPSC[uintptr]` (Go) and `SPSCIndirect` (assembly) in one goroutine. `EnqueueDequeue` times one enqueue followed by one dequeue. `EnqueueWithBatchDrain` reports time per enqueue, including the cost of draining the queue every 1,024 enqueues. The typed queue clears each slot on dequeue. The indirect queue leaves the word in place until the slot is reused.

```bash
make bench-ci BENCH_PATTERN='^BenchmarkSPSC(TypedGo|IndirectAsm)'
```

## Dependencies

- [code.hybscloud.com/iox](https://code.hybscloud.com/iox) — Semantic errors (`ErrWouldBlock`)
- [code.hybscloud.com/atomix](https://code.hybscloud.com/atomix) — Atomic primitives with explicit memory ordering
- [code.hybscloud.com/spin](https://code.hybscloud.com/spin) — Spin primitives

## Platform Support

| Platform | Status |
|----------|--------|
| linux/amd64, linux/arm64 (LSE2) | Production on Linux 6.18+ |
| linux/riscv64, linux/loong64 | Cross-built in CI |
| darwin/amd64, darwin/arm64 | Development. CI tests darwin/arm64. |
| freebsd/amd64, freebsd/arm64 | Development |

## References

- Nikolaev, R. (2019). A Scalable, Portable, and Memory-Efficient Lock-Free FIFO Queue. *DISC 2019 (LIPIcs)*. https://doi.org/10.4230/LIPIcs.DISC.2019.28. Preprint: https://arxiv.org/abs/1908.04511.
- Lamport, L. (1977). Proving the Correctness of Multiprocess Programs. *IEEE Transactions on Software Engineering*, 3(2), 125–143.
- Vyukov, D. (2010). Bounded MPMC Queue. *1024cores.net*. https://1024cores.net/home/lock-free-algorithms/queues/bounded-mpmc-queue.
- Herlihy, M. (1991). Wait-Free Synchronization. *ACM Transactions on Programming Languages and Systems*, 13(1), 124–149.
- Herlihy, M., & Wing, J. M. (1990). Linearizability: A Correctness Condition for Concurrent Objects. *ACM Transactions on Programming Languages and Systems*, 12(3), 463–492.
- Michael, M. M., & Scott, M. L. (1996). Simple, Fast, and Practical Non-Blocking and Blocking Concurrent Queue Algorithms. In *Proceedings of the 15th ACM Symposium on Principles of Distributed Computing (PODC '96)*, pp. 267–275.
- Adve, S. V., & Gharachorloo, K. (1996). Shared Memory Consistency Models: A Tutorial. *IEEE Computer*, 29(12), 66–76.

## License

MIT — see [LICENSE](./LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
