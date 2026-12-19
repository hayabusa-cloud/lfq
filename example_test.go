// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package lfq_test

import (
	"fmt"
	"runtime"
	"unsafe"

	"code.hybscloud.com/lfq"
)

// ExampleNewSPSC reuses one variable to send five independent values.
func ExampleNewSPSC() {
	q := lfq.NewSPSC[int](8)
	var value int
	for i := 1; i <= 5; i++ {
		value = i * 10
		q.Enqueue(&value)
	}

	for range 5 {
		v, _ := q.Dequeue()
		fmt.Println(v)
	}

	// Output:
	// 10
	// 20
	// 30
	// 40
	// 50
}

// ExampleProducer_slice shows which changes the other endpoint can see.
func ExampleProducer_slice() {
	q := lfq.NewSPSC[[]byte](2)
	buf := []byte("go")
	msg := buf
	fmt.Println(q.Enqueue(&msg))

	msg = msg[:1] // Only the local slice changes length.
	received, err := q.Dequeue()
	fmt.Println(string(msg), string(received), err)

	received[0] = 'G' // Both slices still refer to the same bytes.
	fmt.Println(string(buf))

	// Output:
	// <nil>
	// g go <nil>
	// Go
}

// ExampleBuild selects a queue by the number of producers and consumers.
func ExampleBuild() {
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64).SingleProducer().SingleConsumer()))
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64).SingleConsumer()))

	// Use Compact for live workers. The defaults require a fresh batch.
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64).SingleProducer().Compact()))
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64).Compact()))
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64).SingleProducer()))
	fmt.Printf("%T\n", lfq.Build[int](lfq.New(64)))

	// Output:
	// *lfq.SPSC[int]
	// *lfq.MPSC[int]
	// *lfq.SPMCSeq[int]
	// *lfq.MPMCSeq[int]
	// *lfq.SPMC[int]
	// *lfq.MPMC[int]
}

// ExampleNewMPMCIndirect demonstrates pool index passing.
func ExampleNewMPMCIndirect() {
	bufferPool := make([][]byte, 4)
	for i := range bufferPool {
		bufferPool[i] = make([]byte, 1024)
	}

	// Publish one index per buffer. The pool keeps the storage alive.
	q := lfq.NewMPMCIndirect(len(bufferPool))
	for i := range bufferPool {
		q.Enqueue(uintptr(i))
	}

	for range bufferPool {
		idx, _ := q.Dequeue()
		buf := bufferPool[idx]
		fmt.Printf("Got buffer %d with len %d\n", idx, len(buf))
	}

	// Output:
	// Got buffer 0 with len 1024
	// Got buffer 1 with len 1024
	// Got buffer 2 with len 1024
	// Got buffer 3 with len 1024
}

// ExampleNewMPMCPtr demonstrates zero-copy pointer passing.
func ExampleNewMPMCPtr() {
	type Message struct {
		ID   int
		Data string
	}

	q := lfq.NewMPMCPtr(8)

	messages := [...]Message{
		{ID: 1, Data: "hello"},
		{ID: 2, Data: "world"},
	}

	// Pin the whole array once for all handoffs.
	var pin runtime.Pinner
	pin.Pin(&messages)
	defer pin.Unpin()
	for i := range messages {
		q.Enqueue(unsafe.Pointer(&messages[i]))
	}

	// The consumer reads each message before the array is unpinned.
	for {
		ptr, err := q.Dequeue()
		if err != nil {
			break
		}
		msg := (*Message)(ptr)
		fmt.Printf("Message %d: %s\n", msg.ID, msg.Data)
	}

	// Output:
	// Message 1: hello
	// Message 2: world
}

// ExampleIsWouldBlock retries a refused enqueue after the consumer makes room.
func ExampleIsWouldBlock() {
	q := lfq.NewSPSC[int](2)
	q.Enqueue(new(1))
	q.Enqueue(new(2))

	pending := 3
	if err := q.Enqueue(&pending); lfq.IsWouldBlock(err) {
		fmt.Println("pending", pending)
		fmt.Println(q.Dequeue())
		fmt.Println(q.Enqueue(&pending))
	}

	fmt.Println(q.Dequeue())
	fmt.Println(q.Dequeue())
	v, err := q.Dequeue()
	fmt.Println(v, lfq.IsWouldBlock(err))

	// Output:
	// pending 3
	// 1 <nil>
	// <nil>
	// 2 <nil>
	// 3 <nil>
	// 0 true
}

// Example_compactMode passes distinct 63-bit indices, including zero.
func Example_compactMode() {
	q := lfq.New(5).Compact().BuildIndirect()
	fmt.Println("Capacity:", q.Cap())

	// Keep indices distinct while concurrent consumers can observe them.
	for i := range uintptr(5) {
		q.Enqueue(i)
	}
	for {
		idx, err := q.Dequeue()
		if lfq.IsWouldBlock(err) {
			break
		}
		fmt.Println("Index:", idx)
	}

	// Output:
	// Capacity: 8
	// Index: 0
	// Index: 1
	// Index: 2
	// Index: 3
	// Index: 4
}

// Example_bufferPool returns each buffer to the producer after its last use.
func Example_bufferPool() {
	var pool [2][5]byte
	free := lfq.NewSPSCIndirect(len(pool))
	ready := lfq.NewSPSCIndirect(len(pool))
	for i := range pool {
		free.Enqueue(uintptr(i))
	}

	// The producer publishes each buffer once. Both queues fit the entire pool.
	for _, word := range []string{"hello", "world"} {
		idx, _ := free.Dequeue()
		copy(pool[idx][:], word)
		ready.Enqueue(idx)
	}

	// Taking an index from ready frees a queue slot. The buffer is still in use.
	idx, _ := ready.Dequeue()
	_, err := free.Dequeue()
	fmt.Println("Pool exhausted:", lfq.IsWouldBlock(err))
	fmt.Println(string(pool[idx][:]))
	free.Enqueue(idx)

	// The producer can now overwrite the returned buffer.
	reused, _ := free.Dequeue()
	fmt.Println("Returned index:", reused)
	copy(pool[reused][:], "again")
	ready.Enqueue(reused)

	for range 2 {
		idx, _ := ready.Dequeue()
		fmt.Println(string(pool[idx][:]))
		free.Enqueue(idx)
	}

	// Output:
	// Pool exhausted: true
	// hello
	// Returned index: 0
	// world
	// again
}

// Example_batchProcessing demonstrates collecting items into batches.
func Example_batchProcessing() {
	q := lfq.NewSPSC[int](64)

	// Single producer submits items sequentially
	for i := 1; i <= 9; i++ {
		q.Enqueue(new(i))
	}

	// Batch processing: collect up to batchSize items
	batchSize := 4
	batch := make([]int, 0, batchSize)
	batchNum := 0

	for {
		for len(batch) < batchSize {
			v, err := q.Dequeue()
			if err != nil {
				break
			}
			batch = append(batch, v)
		}

		if len(batch) == 0 {
			break
		}

		batchNum++
		fmt.Printf("Batch %d: %v\n", batchNum, batch)
		batch = batch[:0]
	}

	// Output:
	// Batch 1: [1 2 3 4]
	// Batch 2: [5 6 7 8]
	// Batch 3: [9]
}
