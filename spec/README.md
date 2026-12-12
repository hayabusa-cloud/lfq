# Packed sequence cursor helping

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
slots are ready for reuse. These checks assume ordered atomic steps and
cover only the histories above. The [MPMC regression test](../mpmc_128_test.go#L442)
exercises the same pause in Go.

## Run

From this directory, run [TLC](https://github.com/tlaplus/tlaplus/releases)
with the path to `tla2tools.jar`.

```sh
java -cp /path/to/tla2tools.jar tlc2.TLC -config PackedSeq.cfg PackedSeq.tla
```

To reproduce the stall in a scratch copy, replace `Advance` in `Help` alone
with `UNCHANGED <<head, tail>>`. The peer can repeat `load → try → help`
forever, violating `Progress`.
