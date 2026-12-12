# Queue models

The [TLA+ workflow](../.github/workflows/tla.yml) runs TLC from the latest
stable TLA+ tools v1.7.x release. It runs when a model (`.tla`), its
configuration (`.cfg`), or the workflow changes. You can also run it manually.

Before changing how a queue claims, publishes, or releases a slot, model the
change and check FIFO order and progress with a paused worker. Compare the
Go operations with the checked transitions. TLC explores the finite models
under ordered atomic steps. It does not execute Go or check hardware memory
ordering.

## SPSC slot reuse

[SPSC.tla](SPSC.tla) sends five words through a [four-slot typed ring](../spsc.go#L56).
The producer can pause after writing a word but before publishing it.
The consumer can pause after clearing a slot but before releasing it.
The fifth enqueue can succeed only after the consumer releases the first slot.

Each endpoint refreshes its cached peer cursor when the ring appears full
or empty. The model assumes a refresh observes the current cursor.
`RefusalWitness` checks that the refreshed cursor shows a full ring for a
refused enqueue or an empty ring for a refused dequeue.

TLC checks that the cached cursors permit each slot access, that reads
follow FIFO order and that the consumer clears each slot before release.

`CanStep` checks that each unfinished endpoint can take its next step even
if its peer stays paused. `BoundedAttempt` checks that each local step
either ends the attempt or reduces the number of steps left. A call takes
at most four model steps to check the cache, refresh it if needed, access
the slot and publish or release it.

`Delivered` requires all five words to arrive, assuming both endpoints keep
taking steps and the producer retries the same word after a refusal.

## Packed MPMC claims

[PackedFAA.tla](PackedFAA.tla) checks a [packed MPMC queue](../mpmc_128.go#L67)
with nominal capacity two and four physical slots. Producers can all pass
the capacity check before any of them claims a ticket. This lets a burst
[fill the physical ring](../mpmc_128_test.go#L144).

The model starts with zero to four published words and two outstanding
tickets on each side. TLC checks all 15 nonempty groups of active workers
for each starting occupancy. The others stay paused after claiming.
If the first producer pauses, the second can publish at its position.

A [scan](../mpmc_128.go#L120), a pair CAS and a rollback are separate steps.
A consumer can free a slot and a producer can reuse it before another
consumer attempts its CAS. A CAS using the old tag must fail, and the
consumer must scan again.

`RefusalWitness` checks that a producer saw all four slots occupied or a
consumer saw no words when it decided to roll back. The queue can change
before the worker undoes its claim. `Claims` checks both counters against
successful transfers and outstanding tickets.

Each successful producer must publish its ID, zero or one, exactly once.
TLC checks FIFO order and the tag and word in every slot. All active calls
must finish if the group keeps taking steps. The model omits admission
and hint updates.

## Packed sequence cursor helping

A worker can pause after changing a slot but before advancing its cursor.
A peer expects the slot's sequence to equal `tail` for enqueue or `head + 1`
for dequeue. If the sequence is ahead, the peer can advance the cursor
and retry.

[PackedSeq.tla](PackedSeq.tla) checks both distances in two-slot
`IndirectSeq` and `PtrSeq` queues. The opposite side can change the slot
a second time while the cursor stays put.

| Stalled cursor | Sequence one ahead | Sequence two ahead |
|---|---|---|
| [MPSC](../mpsc_128_seq.go#L59) or [MPMC](../mpmc_128_seq.go#L68) `tail` | A producer published A. | A consumer already took A. |
| [SPMC](../spmc_128_seq.go#L76) or [MPMC](../mpmc_128_seq.go#L97) `head` | A consumer took A from a queue holding A and B. | A producer reused A's slot for C. |

With a stalled `tail`, the peer enqueues B, then drains the remaining words.
With a stalled `head`, it takes B and then C if present. The
[MPMC regression test](../mpmc_128_test.go#L442) covers both cursors
stalled after A was published and removed.

Only the peer changes slots after the initial state. `WF_vars(Peer)`
requires it to take a step whenever it stays enabled. The original winners
can advance their cursors through `Resume` or stay paused forever.

`Progress` checks that the peer finishes. `Admitted` rules out a premature
`ErrWouldBlock`. `FIFO` checks the next word and `Released` checks the final
cursors and both slots' reuse tags.

## Run

From this directory, choose a model and supply the path to
[`tla2tools.jar`](https://github.com/tlaplus/tlaplus/releases).

```sh
model=PackedSeq  # or PackedFAA or SPSC
java -cp /path/to/tla2tools.jar tlc2.TLC -config "$model.cfg" "$model.tla"
```

To reproduce the stall in a scratch copy of `PackedSeq.tla`, replace `Advance`
in `Help` alone with `UNCHANGED <<head, tail>>`. The peer can repeat
`load → try → help` forever, violating `Progress`.
