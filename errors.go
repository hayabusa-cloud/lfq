// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package lfq

import "code.hybscloud.com/iox"

// ErrWouldBlock is [iox.ErrWouldBlock]. The call transferred no item.
// A refused enqueue leaves the item with the producer. During live polling,
// a refused dequeue gives no indication that production has ended.
//
// A full queue can refuse an enqueue, and an empty queue can refuse a dequeue.
// [MPSC.Dequeue], [MPSCIndirect.Dequeue], [MPSCPtr.Dequeue], [MPSCSeq.Dequeue],
// and [MPMCSeq.Dequeue] can also return it while a producer is publishing the
// next item. [SPMCSeq.Enqueue] and [MPMCSeq.Enqueue] can return it while a
// consumer is releasing the next slot for reuse.
//
// An event loop can retry on a later turn. A synchronous caller can use
// [iox.Backoff] between attempts and reset it after a successful transfer.
var ErrWouldBlock = iox.ErrWouldBlock

// IsWouldBlock reports whether err indicates the operation would block.
// Delegates to [iox.IsWouldBlock] for wrapped error support.
func IsWouldBlock(err error) bool {
	return iox.IsWouldBlock(err)
}

// IsSemantic reports whether err matches [ErrWouldBlock] or [iox.ErrMore],
// including wrapped errors.
func IsSemantic(err error) bool {
	return iox.IsSemantic(err)
}

// IsNonFailure reports whether err is nil or [IsSemantic] reports true.
func IsNonFailure(err error) bool {
	return iox.IsNonFailure(err)
}
