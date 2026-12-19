// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package lfq

import "unsafe"

// Queue combines a [Producer] and a [Consumer] for a bounded FIFO queue.
// Follow the concrete queue's concurrency contract. In particular, shared
// [SPMC] and [MPMC] queues require the batch protocol in [Drainer].
//
// Cap reports the rounded capacity. Use the result of Enqueue or Dequeue
// to decide whether a transfer succeeded. There is no length operation.
type Queue[T any] interface {
	Producer[T]
	Consumer[T]
	Cap() int
}

// Producer enqueues values without blocking.
type Producer[T any] interface {
	// Enqueue copies *elem by assignment and returns nil on success.
	// On [ErrWouldBlock], the producer retains the item and can retry it.
	//
	// After success, the producer can reassign its variable. A slice still
	// shares its backing array with the copy. Wait for the consumer's last
	// use before overwriting the shared elements.
	Enqueue(elem *T) error
}

// Consumer dequeues values without blocking.
type Consumer[T any] interface {
	// Dequeue returns the next value and nil, or the zero value and
	// [ErrWouldBlock] if the next item is unavailable. A successful dequeue
	// clears the queue slot. The caller may still hold references in T.
	Dequeue() (T, error)
}

// QueueIndirect passes uintptr handles such as indices into a buffer pool.
// Keep the pool alive and return each borrowed index exactly once after the
// buffer's last use. See [Builder.BuildIndirect] for compact handle limits.
type QueueIndirect interface {
	ProducerIndirect
	ConsumerIndirect
	Cap() int
}

// ProducerIndirect enqueues uintptr values (non-blocking).
type ProducerIndirect interface {
	// Enqueue returns nil after adding elem to the queue. On [ErrWouldBlock],
	// the caller may retry the same value.
	Enqueue(elem uintptr) error
}

// ConsumerIndirect dequeues uintptr values (non-blocking).
type ConsumerIndirect interface {
	// Dequeue removes and returns an element from the queue.
	// Returns 0 and [ErrWouldBlock] if the next item is unavailable.
	Dequeue() (uintptr, error)
}

// QueuePtr is the combined interface for unsafe.Pointer queues.
//
// A successful enqueue transfers ownership. The consumer receives the same
// pointer. Packed pointer queues store address bits, so the caller must keep
// each Go object live at a stable address until its consumer takes ownership.
//
// A package-level array provides stable storage. The producer may reuse a
// slot after the consumer returns it.
//
//	type Message struct {
//		Data []byte
//	}
//
//	var messages [1024]Message
//	var q = lfq.NewMPMCPtr(len(messages))
//
//	func publish(i int) error {
//		return q.Enqueue(unsafe.Pointer(&messages[i]))
//	}
//
//	func receive() (*Message, error) {
//		ptr, err := q.Dequeue()
//		return (*Message)(ptr), err
//	}
type QueuePtr interface {
	ProducerPtr
	ConsumerPtr
	Cap() int
}

// ProducerPtr enqueues unsafe.Pointer values (non-blocking).
type ProducerPtr interface {
	// Enqueue returns nil on a successful handoff. On [ErrWouldBlock],
	// the caller retains ownership of elem and may retry.
	Enqueue(elem unsafe.Pointer) error
}

// ConsumerPtr dequeues unsafe.Pointer values (non-blocking).
type ConsumerPtr interface {
	// Dequeue removes and returns an element from the queue.
	// Returns nil and [ErrWouldBlock] if the next item is unavailable.
	Dequeue() (unsafe.Pointer, error)
}

// Drainer marks the end of production on fetch-and-add queues. The caller
// must stop new enqueues and wait for all producers before calling Drain.
// The consumer still calls Dequeue to remove each item.
//
// When sharing [MPMC], [SPMC], [SPMCIndirect] or [SPMCPtr], use a fresh
// queue for one batch of at most Cap() items. After all enqueues return,
// call Drain to disable the dequeue threshold. Only then may one consumer
// make the first Dequeue call and continue until [ErrWouldBlock].
//
// For live polling or concurrent consumers use [MPMCSeq], [SPMCSeq],
// [SPMCIndirectSeq] or [SPMCPtrSeq], respectively. The default MPSC queues
// accept Drain as a hint. On [MPMCIndirect] and [MPMCPtr] it is a no-op.
// SPSC and sequence queues have no Drain method.
type Drainer interface {
	// Drain signals that all producers have finished. For the batch protocol
	// in [Drainer], call it before the first Dequeue.
	Drain()
}
