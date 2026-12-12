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

[PackedFAA.tla](PackedFAA.tla) starts after two producers and two consumers
claim tickets in a capacity-two [packed MPMC queue](../mpmc_128.go#L67).
Neither producer has published. TLC checks all 15 nonempty groups of active
workers. The others stay paused after claiming their tickets. If both
producers pause, the active consumers must roll back and return
`ErrWouldBlock`. If only the second producer runs, it can publish at the
first position.

Only the first two positions of the four-slot ring are reachable, so
[`position`](../mpmc_128.go#L120) can choose between them using the first tag.
Scans, pair CAS and claim rollback are separate steps. A consumer that
observes an empty queue must undo its claim even if a producer publishes
before the rollback.

Each producer sends its own ID, zero or one. TLC checks that each successful
producer publishes its ID exactly once and that consumers take values in
publication order. It also checks slot contents, claim accounting and the
empty observation. All active calls must finish if the group keeps taking
steps. The model ends before slot reuse and omits admission and hint updates.

## Packed sequence cursor helping

A producer or consumer can pause between updating a slot and advancing its
cursor. A peer that sees the newer sequence can advance the cursor and retry.
[PackedSeq.tla](PackedSeq.tla) checks this handoff in two-slot `IndirectSeq`
and `PtrSeq` queues.

| Queue | State at the pause | What the peer must do |
|---|---|---|
| [MPSC](../mpsc_128_seq.go#L59) | A producer published A. `tail` still points to A. | Enqueue B, then dequeue A and B |
| [SPMC](../spmc_128_seq.go#L76) | A consumer took A from a full queue. `head` still points to A's slot. | Dequeue B |
| [MPMC](../mpmc_128_seq.go#L68) | A producer published A and a consumer took it. Both cursors still point to A's slot. | Enqueue B, then dequeue B |

After the pause, only the peer changes slot contents. `WF_vars(Peer)` requires
the peer to take a step whenever it stays enabled. A winner can still advance
its cursor through `Resume`, but it may also stay paused forever.

`Progress` checks that the peer finishes. `Admitted` rules out a premature
`ErrWouldBlock`. `FIFO` checks the next word and `Released` checks that both
slots are ready for reuse. The [MPMC regression test](../mpmc_128_test.go#L442)
exercises the same pause in Go.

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
