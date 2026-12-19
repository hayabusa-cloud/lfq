# lfq

Use `code.hybscloud.com/lfq` for bounded FIFO handoffs between goroutines. Build with [Atomix Go](README.md#compiler-requirement) based on Go 1.27 or later.

- [Choose a queue](README.md#queue-types) by which calls can overlap. For live typed queues, use `SPSC` or `MPSC` with one consumer and `SPMCSeq` or `MPMCSeq` with several. Count paused enqueues toward the default MPSC limit of `Cap()`.
- Shared `SPMC[T]`, `MPMC[T]`, `SPMCIndirect` and `SPMCPtr` require [one fresh batch](README.md#one-batch-on-a-fresh-queue). Join the producers and call `Drain` before a single consumer starts.
- [Track ownership](agents/handoff.md) through a refusal, a successful transfer and final use. Typed queues copy by assignment. Check the [handle and pointer requirements](README.md#handles-and-pointers) before sharing pool storage.

From the module root, run `go test -timeout=20s -run '^Example' -v .` with the selected compiler. The [race build](README.md#race-detection) omits concurrent examples.
