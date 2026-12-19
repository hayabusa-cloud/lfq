# When can the producer reuse a buffer?

The [two-slot example](../README.md#overview) shows when the queue accepts an item. The [slice example](../README.md#what-the-queue-copies) shows which bytes the consumer can still reach.

1. **Refused.** If `lfq.IsWouldBlock(err)` is true after `Enqueue`, keep the item. Retry on a later turn or use `iox.Backoff` when the consumer can run independently.
2. **Accepted.** After `Enqueue(&msg)` succeeds, the producer can reassign `msg`. A slice still shares its backing array. Leave the bytes to the consumer.
3. **Dequeued.** A queue slot is free. The consumer may still be reading the buffer. Return its index once, after the last use. If the return queue refuses the index, the consumer still owns it.

For a single producer and consumer, [`Example_bufferPool`](../example_test.go) uses two `SPSCIndirect` queues. One carries ready indices to the consumer. The other returns free indices to the producer. Check your caller with the pool exhausted and the consumer paused after dequeue. Only a returned index permits reuse.
