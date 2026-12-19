// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package lfq

import (
	"code.hybscloud.com/atomix"
	"code.hybscloud.com/spin"
)

// MPMCSeq is a CAS-based multi-producer multi-consumer bounded queue.
//
// Producers and consumers use CAS to claim positions. A slot's sequence
// distinguishes publication from reservation, even for duplicate values.
// A paused caller can delay the next transfer. Other callers can finish
// with [ErrWouldBlock] while the slot is being published or released.
//
// Use [MPMC] for a fresh batch with a single draining consumer.
//
// For capacity n the ring has n slots. Each holds T, an 8-byte sequence
// number and 56 bytes of padding.
type MPMCSeq[T any] struct {
	_        pad
	tail     atomix.Uint64 // Producer index
	_        pad
	head     atomix.Uint64 // Consumer index
	_        pad
	buffer   []mpmcSeqSlot[T]
	mask     uint64
	capacity uint64
}

type mpmcSeqSlot[T any] struct {
	seq  atomix.Uint64
	data T
	_    padShort // Pad to cache line
}

// NewMPMCSeq creates a new CAS-based MPMC queue.
// Capacity rounds up to the next power of 2.
func NewMPMCSeq[T any](capacity int) *MPMCSeq[T] {
	q := &MPMCSeq[T]{}
	q.Init(capacity)
	return q
}

// Init initializes a zero-value MPMCSeq queue in place.
// Capacity rounds up to the next power of 2.
func (q *MPMCSeq[T]) Init(capacity int) {
	if capacity < 2 {
		panic("lfq: capacity must be >= 2")
	}

	n := uint64(roundToPow2(capacity))
	q.buffer = make([]mpmcSeqSlot[T], n)
	q.mask = n - 1
	q.capacity = n

	for i := range n {
		q.buffer[i].seq.StoreRelaxed(i)
	}
}

// Enqueue adds an element to the queue.
// It returns [ErrWouldBlock] if the queue is full or a consumer is still
// releasing the next slot for reuse.
func (q *MPMCSeq[T]) Enqueue(elem *T) error {
	sw := spin.Wait{}
	for {
		tail := q.tail.LoadAcquire()
		slot := &q.buffer[tail&q.mask]
		seq := slot.seq.LoadAcquire()
		diff := int64(seq) - int64(tail)

		if diff == 0 {
			if q.tail.CompareAndSwapAcqRel(tail, tail+1) {
				slot.data = *elem
				slot.seq.StoreRelease(tail + 1)
				return nil
			}
		} else if diff < 0 {
			return ErrWouldBlock
		}
		sw.Once()
	}
}

// Dequeue removes and returns an element from the queue.
// It returns the zero value and [ErrWouldBlock] if the queue is empty or
// a producer is still publishing the next item.
func (q *MPMCSeq[T]) Dequeue() (T, error) {
	sw := spin.Wait{}
	for {
		head := q.head.LoadAcquire()
		slot := &q.buffer[head&q.mask]
		seq := slot.seq.LoadAcquire()
		diff := int64(seq) - int64(head+1)

		if diff == 0 {
			if q.head.CompareAndSwapAcqRel(head, head+1) {
				elem := slot.data
				var zero T
				slot.data = zero
				slot.seq.StoreRelease(head + q.capacity)
				return elem, nil
			}
		} else if diff < 0 {
			var zero T
			return zero, ErrWouldBlock
		}
		sw.Once()
	}
}

// Cap returns the queue capacity.
func (q *MPMCSeq[T]) Cap() int {
	return int(q.capacity)
}
