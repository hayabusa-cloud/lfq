// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package lfq

import (
	"math/bits"
	"unsafe"

	"code.hybscloud.com/atomix"
	"code.hybscloud.com/spin"
)

// MPSCIndirect is an FAA-based MPSC queue for uintptr values.
// At most Cap() calls to Enqueue may be in flight, including paused calls.
//
// Uses 128-bit atomic operations to pack cycle and value into a single
// atomic entry. Based on SCQ algorithm with 2n slots for capacity n.
//
// Entry format: [lo=cycle | hi=value]
//
// Each of the 2n slots holds a 16-byte entry padded to 64 bytes.
type MPSCIndirect struct {
	_        pad
	head     atomix.Uint64 // Consumer index (single consumer writes, but producers read)
	_        pad
	tail     atomix.Uint64 // Producer index (FAA)
	_        pad
	draining atomix.Bool // Drain mode: no more enqueues
	_        pad
	buffer   []mpmc128Slot
	capacity uint64
	shift    uint64 // log2(capacity)
	mask     uint64
}

// NewMPSCIndirect creates a new FAA-based MPSC queue for uintptr values.
// Capacity rounds up to the next power of 2.
func NewMPSCIndirect(capacity int) *MPSCIndirect {
	q := &MPSCIndirect{}
	q.Init(capacity)
	return q
}

// Init initializes a zero-value MPSCIndirect queue in place.
// Capacity rounds up to the next power of 2.
func (q *MPSCIndirect) Init(capacity int) {
	if capacity < 2 {
		panic("lfq: capacity must be >= 2")
	}

	n := uint64(roundToPow2(capacity))
	size := n * 2
	shift := uint64(bits.TrailingZeros64(n))

	q.buffer = make([]mpmc128Slot, size)
	q.capacity = n
	q.shift = shift
	q.mask = size - 1

	for i := range size {
		q.buffer[i].entry.StoreRelaxed(i>>(shift&63), 0)
	}
}

// Drain signals that no more enqueues will occur.
// This is a hint for graceful shutdown — the caller ensures no further
// enqueues will be attempted after calling Drain.
func (q *MPSCIndirect) Drain() {
	q.draining.StoreRelease(true)
}

// Enqueue adds an element to the queue. At most Cap() calls may overlap.
// Returns ErrWouldBlock if the queue is full.
func (q *MPSCIndirect) Enqueue(elem uintptr) error {
	sw := spin.Wait{}
	for {
		// Early check: if queue appears full, don't waste a position
		tail := q.tail.LoadAcquire()
		head := q.head.LoadRelaxed() // Atomic read (written by consumer)
		if tail >= head+q.capacity {
			return ErrWouldBlock
		}

		// FAA to blindly claim position (true SCQ)
		myTail := q.tail.AddAcqRel(1) - 1

		slot := &q.buffer[myTail&q.mask]
		expectedCycle := myTail >> (q.shift & 63)

		// Check slot and try to write atomically (128-bit CAS)
		slotCycle, valHi := slot.entry.LoadAcquire()

		if slotCycle == expectedCycle {
			// Slot ready - atomically update cycle AND store value
			if slot.entry.CompareAndSwapAcqRel(expectedCycle, valHi, expectedCycle+1, uint64(elem)) {
				return nil
			}
		}

		if int64(slotCycle) < int64(expectedCycle) {
			return ErrWouldBlock // Queue full
		}

		// slotCycle > expectedCycle or CAS failed: another producer used this slot
		sw.Once()
	}
}

// Dequeue removes and returns an element (single consumer only).
// It returns 0 and [ErrWouldBlock] if the queue is empty or a producer
// is still publishing the next item.
func (q *MPSCIndirect) Dequeue() (uintptr, error) {
	head := q.head.LoadRelaxed()
	cycle := head >> (q.shift & 63)
	slot := &q.buffer[head&q.mask]

	slotCycle, valHi := slot.entry.LoadAcquire()

	if slotCycle != cycle+1 {
		return 0, ErrWouldBlock
	}

	nextEnqCycle := cycle + 2
	slot.entry.StoreRelease(nextEnqCycle, 0)
	q.head.StoreRelaxed(head + 1)

	return uintptr(valHi), nil
}

// Cap returns the queue capacity.
func (q *MPSCIndirect) Cap() int {
	return int(q.capacity)
}

// MPSCPtr is an FAA-based MPSC queue for unsafe.Pointer values.
// At most Cap() calls to Enqueue may be in flight, including paused calls.
//
// Uses 128-bit atomic operations. Based on SCQ algorithm with 2n slots.
//
// Entry format: [lo=cycle | hi=pointer as uint64]
//
// Each of the 2n slots holds a 16-byte entry padded to 64 bytes.
type MPSCPtr struct {
	_        pad
	head     atomix.Uint64 // Consumer index (single consumer writes, but producers read)
	_        pad
	tail     atomix.Uint64 // Producer index (FAA)
	_        pad
	draining atomix.Bool // Drain mode: no more enqueues
	_        pad
	buffer   []mpmc128Slot
	capacity uint64
	shift    uint64 // log2(capacity)
	mask     uint64
}

// NewMPSCPtr creates a new FAA-based MPSC queue for unsafe.Pointer values.
// Capacity rounds up to the next power of 2.
func NewMPSCPtr(capacity int) *MPSCPtr {
	q := &MPSCPtr{}
	q.Init(capacity)
	return q
}

// Init initializes a zero-value MPSCPtr queue in place.
// Capacity rounds up to the next power of 2.
func (q *MPSCPtr) Init(capacity int) {
	if capacity < 2 {
		panic("lfq: capacity must be >= 2")
	}

	n := uint64(roundToPow2(capacity))
	size := n * 2
	shift := uint64(bits.TrailingZeros64(n))

	q.buffer = make([]mpmc128Slot, size)
	q.capacity = n
	q.shift = shift
	q.mask = size - 1

	for i := range size {
		q.buffer[i].entry.StoreRelaxed(i>>(shift&63), 0)
	}
}

// Drain signals that no more enqueues will occur.
// This is a hint for graceful shutdown — the caller ensures no further
// enqueues will be attempted after calling Drain.
func (q *MPSCPtr) Drain() {
	q.draining.StoreRelease(true)
}

// Enqueue adds an element to the queue. At most Cap() calls may overlap.
// Returns ErrWouldBlock if the queue is full.
func (q *MPSCPtr) Enqueue(elem unsafe.Pointer) error {
	sw := spin.Wait{}
	for {
		tail := q.tail.LoadAcquire()
		head := q.head.LoadRelaxed()
		if tail >= head+q.capacity {
			return ErrWouldBlock
		}

		myTail := q.tail.AddAcqRel(1) - 1

		slot := &q.buffer[myTail&q.mask]
		expectedCycle := myTail >> (q.shift & 63)

		slotCycle, valHi := slot.entry.LoadAcquire()

		if slotCycle == expectedCycle {
			if slot.entry.CompareAndSwapAcqRel(expectedCycle, valHi, expectedCycle+1, uint64(uintptr(elem))) {
				return nil
			}
		}

		if int64(slotCycle) < int64(expectedCycle) {
			return ErrWouldBlock // Queue full
		}
		sw.Once()
	}
}

// Dequeue removes and returns an element (single consumer only).
// It returns nil and [ErrWouldBlock] if the queue is empty or a producer
// is still publishing the next item.
func (q *MPSCPtr) Dequeue() (unsafe.Pointer, error) {
	head := q.head.LoadRelaxed()
	cycle := head >> (q.shift & 63)
	slot := &q.buffer[head&q.mask]

	slotCycle, valHi := slot.entry.LoadAcquire()

	if slotCycle != cycle+1 {
		return nil, ErrWouldBlock
	}

	nextEnqCycle := cycle + 2
	slot.entry.StoreRelease(nextEnqCycle, 0)
	q.head.StoreRelaxed(head + 1)

	return *(*unsafe.Pointer)(unsafe.Pointer(&valHi)), nil
}

// Cap returns the queue capacity.
func (q *MPSCPtr) Cap() int {
	return int(q.capacity)
}
