// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

//go:build !race

// Concurrent examples use Atomix synchronization that the race detector
// cannot fully observe. Sequential examples stay in both builds.

package lfq_test

import (
	"fmt"
	"sync"

	"code.hybscloud.com/atomix"
	"code.hybscloud.com/iox"
	"code.hybscloud.com/lfq"
)

// ExampleNewMPMC drains one fresh batch with a single consumer.
func ExampleNewMPMC() {
	// The entire batch must fit before the first dequeue.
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

	wg.Wait() // Every final Enqueue has returned.
	q.Drain()
	for {
		msg, err := q.Dequeue()
		if lfq.IsWouldBlock(err) {
			break
		}
		fmt.Println(msg)
	}

	// Unordered output:
	// msg from producer 0
	// msg from producer 1
	// msg from producer 2
}

// ExampleMPSC_eventAggregation consumes events while three sources publish.
func ExampleMPSC_eventAggregation() {
	type Event struct {
		Source int
		Value  int
	}

	const sources = 3
	const readings = 3

	// Allow one outstanding enqueue per source, including paused sources.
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

	// Only the consumer updates the totals. A temporary gap leaves them unchanged.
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
	var sum int
	for source, total := range totals {
		fmt.Println("Source", source, "total", total)
		sum += total
	}
	fmt.Printf("Total events: %d, Sum of values: %d\n", count, sum)

	// Output:
	// Source 0 total 6
	// Source 1 total 6
	// Source 2 total 6
	// Total events: 9, Sum of values: 18
}

// Example_workerPool lets three workers poll while one producer submits jobs.
func Example_workerPool() {
	type Job struct {
		ID    int
		Input int
	}

	jobs := lfq.NewSPMCSeq[Job](4)
	results := make([]int, 5)
	var wg sync.WaitGroup
	var completed atomix.Int32

	// Start 3 workers
	for range 3 {
		wg.Go(func() {
			backoff := iox.Backoff{}
			for completed.Load() < int32(len(results)) {
				job, err := jobs.Dequeue()
				if lfq.IsWouldBlock(err) {
					backoff.Wait()
					continue
				}
				backoff.Reset()
				results[job.ID] = job.Input * job.Input
				completed.Add(1)
			}
		})
	}

	// Submit 5 jobs
	backoff := iox.Backoff{}
	for i := range results {
		job := Job{ID: i, Input: i + 1}
		for lfq.IsWouldBlock(jobs.Enqueue(&job)) {
			backoff.Wait()
		}
		backoff.Reset()
	}

	wg.Wait()

	// Print results
	for i, r := range results {
		fmt.Printf("Job %d: %d² = %d\n", i, i+1, r)
	}

	// Output:
	// Job 0: 1² = 1
	// Job 1: 2² = 4
	// Job 2: 3² = 9
	// Job 3: 4² = 16
	// Job 4: 5² = 25
}

// Example_pipeline demonstrates a multi-stage pipeline using SPSC queues.
func Example_pipeline() {
	// Generate → Double → Collect
	stage1to2 := lfq.NewSPSC[int](8) // Generate → Double
	stage2to3 := lfq.NewSPSC[int](8) // Double → Collect

	var wg sync.WaitGroup

	// Stage 1: Generate numbers 1-5
	wg.Add(1)
	go func() {
		defer wg.Done()
		backoff := iox.Backoff{}
		for i := 1; i <= 5; i++ {
			v := i
			for stage1to2.Enqueue(&v) != nil {
				backoff.Wait()
			}
			backoff.Reset()
		}
	}()

	// Stage 2: Double each number
	wg.Add(1)
	go func() {
		defer wg.Done()
		backoffDeq := iox.Backoff{}
		backoffEnq := iox.Backoff{}
		processed := 0
		for processed < 5 {
			v, err := stage1to2.Dequeue()
			if err != nil {
				backoffDeq.Wait()
				continue
			}
			backoffDeq.Reset()
			doubled := v * 2
			for stage2to3.Enqueue(&doubled) != nil {
				backoffEnq.Wait()
			}
			backoffEnq.Reset()
			processed++
		}
	}()

	// Stage 3 collects the results. The caller reads them after wg.Wait returns.
	results := make([]int, 0, 5)
	wg.Add(1)
	go func() {
		defer wg.Done()
		backoff := iox.Backoff{}
		for len(results) < 5 {
			v, err := stage2to3.Dequeue()
			if err != nil {
				backoff.Wait()
				continue
			}
			backoff.Reset()
			results = append(results, v)
		}
	}()

	wg.Wait()

	for i, v := range results {
		fmt.Printf("Stage output %d: %d\n", i, v)
	}

	// Output:
	// Stage output 0: 2
	// Stage output 1: 4
	// Stage output 2: 6
	// Stage output 3: 8
	// Stage output 4: 10
}
