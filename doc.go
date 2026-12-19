// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package lfq provides bounded FIFO queues for non-blocking handoffs
// between goroutines.
//
// # Sending a value
//
// [Producer.Enqueue] copies the value at its argument by assignment. A nil
// error means the queue accepted the value. On [ErrWouldBlock] the producer
// still has the item and can retry it when the consumer makes room.
//
//	q := lfq.NewSPSC[int](2)
//	q.Enqueue(new(1))
//	q.Enqueue(new(2))
//
//	pending := 3
//	if err := q.Enqueue(&pending); lfq.IsWouldBlock(err) {
//		fmt.Println(q.Dequeue())         // 1 <nil>
//		fmt.Println(q.Enqueue(&pending)) // <nil>
//	}
//	fmt.Println(q.Dequeue()) // 2 <nil>
//	fmt.Println(q.Dequeue()) // 3 <nil>
//
// After a successful enqueue the producer can reassign its variable. A copied
// slice still shares the original backing array. Dequeue frees the queue slot,
// but the producer must wait for the consumer's last use before overwriting
// the shared bytes. A pool can make that handoff explicit by returning an
// index through a second queue.
//
// # Choosing a queue
//
// Count the goroutines that can call Enqueue and Dequeue at the same time.
// For consumers that poll while producers are active, use these typed queues:
//
//   - [NewSPSC] connects one producer to one consumer, as in a pipeline.
//   - [NewMPSC] lets several sources feed one consumer. At most Cap() calls
//     to Enqueue may overlap, including paused calls. The same limit applies
//     to [MPSCIndirect] and [MPSCPtr]. [NewMPSCSeq] uses one slot per item.
//   - [NewSPMCSeq] distributes one producer's work among several consumers.
//   - [NewMPMCSeq] supports several producers and several consumers.
//
// Shared [SPMC], [MPMC], [SPMCIndirect] and [SPMCPtr] queues require a fresh
// batch of at most Cap() items. Wait for all producers to finish, call
// [Drainer.Drain] before the first dequeue, then let a single consumer take
// the batch. For live polling of handles or pointers with one producer and
// multiple consumers, use [NewSPMCIndirectSeq] or [NewSPMCPtrSeq].
//
// [Build] chooses a typed queue from [Builder.SingleProducer] and
// [Builder.SingleConsumer]. With multiple consumers, specify [Builder.Compact]
// to select the live sequence queue. The default in that case is a batch queue.
//
// # Capacity and progress
//
// Constructors panic for capacities below two and round up to a power of two.
// For capacity n, SPSC and compact queues use n slots. The default fetch-and-add
// rings use 2n. In the default MPSC queues, P overlapping producers can pass
// the capacity check together and temporarily exceed Cap() by up to P-1 items.
// [MPMCIndirect] and [MPMCPtr] also permit overlapping producers to exceed
// the nominal capacity. Both support live polling.
//
// A wait-free call finishes in finitely many of its own steps even if every
// other caller pauses. SPSC operations are wait-free. Each refreshes its
// cached copy of the other cursor at most once.
//
// A lock-free queue guarantees that some call finishes while callers keep
// taking queue steps. An individual call may starve.
//
// A call returning [ErrWouldBlock] finishes without transferring an item.
// During live polling, another caller may still be publishing the next item
// or releasing a slot. The signal says nothing about the end of production.
//
// An event loop can service other work before retrying. A synchronous caller
// can use [code.hybscloud.com/iox.Backoff] between attempts and reset it on
// success. Keep the consumer able to run while the producer waits.
//
// # Handles and pointers
//
// [QueueIndirect] passes uintptr indices into storage managed by the caller.
// Outside SPSC, [Builder.Compact] with [Builder.BuildIndirect] reserves the
// high bit. Concurrent consumers also need distinct handles while they can
// observe them. For repeated or full-width handles, use [NewSPMCIndirectSeq]
// with one producer or [NewMPMCIndirectSeq] with several.
//
// [QueuePtr] passes unsafe.Pointer values. Packed queues store address bits.
// Keep a typed reference to each Go object and ensure its address stays
// stable until the consumer takes ownership. See [runtime.Pinner].
//
// # Build and test
//
// Production builds and benchmarks use Atomix Go on Linux 6.18 or later
// on amd64 or arm64 with LSE2. The race detector cannot observe all Atomix
// assembly synchronization. Race builds omit concurrent examples, and
// some tests skip when [RaceEnabled] is true. The normal build includes
// both sequential and concurrent examples.
package lfq
