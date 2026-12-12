\* ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
\* Use of this source code is governed by a MIT-style
\* license that can be found in the LICENSE file.

---- MODULE PackedSeq ----
EXTENDS Naturals

\* Two slots. A winner can pause between changing a pair and advancing
\* its cursor. A peer enqueues B if needed, then reads the remaining words.
VARIABLES start, head, tail, a, b, put, pc, pos, taken
vars == <<start, head, tail, a, b, put, pc, pos, taken>>
Pair(tag, word) == [seq |-> tag, value |-> word]

\* Words A, B and C have values 1, 2 and 3.
\* The publisher of A paused. A consumer may already have taken A.
\* In MPMC that consumer can pause before advancing head as well.
AfterPublish(k, removed) ==
    start = [kind |-> k, lateHead |-> (removed /\ k = "MPMC"), last |-> 2]
    /\ tail = 0 /\ head = (IF removed /\ k = "MPSC" THEN 1 ELSE 0)
    /\ a = (IF removed THEN Pair(2, 0) ELSE Pair(1, 1)) /\ b = Pair(1, 0)
    /\ taken = (IF removed THEN 1 ELSE 0) /\ put = TRUE

\* The consumer of A paused with B still queued. C may have reused A's slot.
AfterTake(k, words) ==
    start = [kind |-> k, lateHead |-> TRUE, last |-> words]
    /\ head = 0 /\ tail = words /\ taken = 1 /\ put = FALSE
    /\ a = (IF words = 2 THEN Pair(2, 0) ELSE Pair(3, 3)) /\ b = Pair(2, 2)

Init == pc = "load" /\ pos = 0
        /\ ((\E k \in {"MPSC", "MPMC"} : \E r \in {FALSE, TRUE} : AfterPublish(k, r))
            \/ (\E k \in {"SPMC", "MPMC"} : \E n \in {2, 3} : AfterTake(k, n)))

\* A delayed winner can still advance a cursor after the peer's load.
Resume == ((tail = 0 /\ tail' = 1 /\ UNCHANGED head)
           \/ (start.lateHead /\ head = 0 /\ head' = 1 /\ UNCHANGED tail))
          /\ UNCHANGED <<start, a, b, put, pc, pos, taken>>

Cursor == IF put THEN tail ELSE head
\* Positions 0 and 2 share the first slot.
Slot == IF pos = 1 THEN b ELSE a
Expected == IF put THEN pos ELSE pos + 1
Replacement == IF put THEN Pair(pos + 1, 2) ELSE Pair(pos + 2, 0)
Blocked == (start.kind = "MPSC" /\ put /\ pos >= head + 2)
           \/ (start.kind = "SPMC" /\ ~put /\ pos >= tail)
           \/ (start.kind = "MPSC" /\ ~put /\ Slot.seq # Expected)
Advance == tail' = (IF put /\ tail = pos THEN pos + 1 ELSE tail)
           /\ head' = (IF ~put /\ head = pos THEN pos + 1 ELSE head)

Load == pc = "load" /\ pos' = Cursor /\ pc' = "try"
        /\ UNCHANGED <<start, head, tail, a, b, put, taken>>

\* Only the peer can change a slot after Init. A tag ahead of the
\* expected one lets another producer or consumer help the winner.
Try == pc = "try" /\ UNCHANGED <<start, head, tail, put, pos>>
       /\ (IF Blocked \/ Slot.seq < Expected THEN
               pc' = "refused" /\ UNCHANGED <<a, b, taken>>
           ELSE IF Slot.seq > Expected THEN
               pc' = "help" /\ UNCHANGED <<a, b, taken>>
           ELSE
               pc' = "return" /\ a' = (IF pos = 1 THEN a ELSE Replacement)
               /\ b' = (IF pos = 1 THEN Replacement ELSE b)
               /\ taken' = (IF put THEN taken ELSE Slot.value))

Help == pc = "help" /\ Advance /\ pc' = "load"
        /\ UNCHANGED <<start, a, b, put, pos, taken>>
Return == pc = "return" /\ Advance /\ put' = FALSE
          /\ pc' = (IF ~put /\ pos + 1 = start.last THEN "done" ELSE "load")
          /\ UNCHANGED <<start, a, b, pos, taken>>

Finished == pc = "done" \/ pc = "refused"
Peer == Load \/ Try \/ Help \/ Return
Next == Peer \/ Resume \/ (Finished /\ UNCHANGED vars)
\* A stalled peer must never force a winner to resume.
Spec == Init /\ [][Next]_vars /\ WF_vars(Peer)

Admitted == pc # "refused"
FIFO == (pc = "try" /\ ~put /\ Slot.seq = Expected) => Slot.value = taken + 1
Released == pc = "done" => (head = start.last /\ tail = head /\ taken = head
                           /\ a = Pair(IF head = 2 THEN 2 ELSE 4, 0)
                           /\ b = Pair(3, 0))
Progress == <>Finished
====
