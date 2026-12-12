\* ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
\* Use of this source code is governed by a MIT-style
\* license that can be found in the LICENSE file.

---- MODULE PackedSeq ----
EXTENDS Naturals

\* Two slots. A winner can pause between changing a pair and advancing
\* its cursor. A peer enqueues B if needed, then reads the remaining words.
VARIABLES kind, head, tail, a, b, put, pc, pos, taken
vars == <<kind, head, tail, a, b, put, pc, pos, taken>>
Pair(tag, word) == [seq |-> tag, value |-> word]

\* A = 1, B = 2. MPSC published A. SPMC filled A,B and took A.
\* MPMC published and took A with both cursors still at zero.
Init == \E k \in {"MPSC", "SPMC", "MPMC"} :
    kind = k /\ head = 0 /\ tail = (IF k = "SPMC" THEN 2 ELSE 0)
    /\ a = (IF k = "MPSC" THEN Pair(1, 1) ELSE Pair(2, 0))
    /\ b = (IF k = "SPMC" THEN Pair(2, 2) ELSE Pair(1, 0))
    /\ taken = (IF k = "MPSC" THEN 0 ELSE 1)
    /\ put = (k # "SPMC") /\ pc = "load" /\ pos = 0

\* A delayed winner can still advance a cursor after the peer's load.
Resume == ((kind # "SPMC" /\ tail = 0 /\ tail' = 1 /\ UNCHANGED head)
           \/ (kind # "MPSC" /\ head = 0 /\ head' = 1 /\ UNCHANGED tail))
          /\ UNCHANGED <<kind, a, b, put, pc, pos, taken>>

Cursor == IF put THEN tail ELSE head
Slot == IF pos = 0 THEN a ELSE b
Expected == IF put THEN pos ELSE pos + 1
Replacement == IF put THEN Pair(pos + 1, 2) ELSE Pair(pos + 2, 0)
Blocked == (kind = "MPSC" /\ put /\ pos >= head + 2)
           \/ (kind = "SPMC" /\ ~put /\ pos >= tail)
           \/ (kind = "MPSC" /\ ~put /\ Slot.seq # Expected)
Advance == tail' = (IF put /\ tail = pos THEN pos + 1 ELSE tail)
           /\ head' = (IF ~put /\ head = pos THEN pos + 1 ELSE head)

Load == pc = "load" /\ pos' = Cursor /\ pc' = "try"
        /\ UNCHANGED <<kind, head, tail, a, b, put, taken>>

\* Only the peer can change a slot after Init. A tag ahead of the
\* expected one lets another producer or consumer help the winner.
Try == pc = "try" /\ UNCHANGED <<kind, head, tail, put, pos>>
       /\ (IF Blocked \/ Slot.seq < Expected THEN
               pc' = "refused" /\ UNCHANGED <<a, b, taken>>
           ELSE IF Slot.seq > Expected THEN
               pc' = "help" /\ UNCHANGED <<a, b, taken>>
           ELSE
               pc' = "return" /\ a' = (IF pos = 0 THEN Replacement ELSE a)
               /\ b' = (IF pos = 1 THEN Replacement ELSE b)
               /\ taken' = (IF put THEN taken ELSE Slot.value))

Help == pc = "help" /\ Advance /\ pc' = "load"
        /\ UNCHANGED <<kind, a, b, put, pos, taken>>
Return == pc = "return" /\ Advance /\ put' = FALSE
          /\ pc' = (IF ~put /\ pos = 1 THEN "done" ELSE "load")
          /\ UNCHANGED <<kind, a, b, pos, taken>>

Finished == pc = "done" \/ pc = "refused"
Peer == Load \/ Try \/ Help \/ Return
Next == Peer \/ Resume \/ (Finished /\ UNCHANGED vars)
\* A stalled peer must never force a winner to resume.
Spec == Init /\ [][Next]_vars /\ WF_vars(Peer)

Admitted == pc # "refused"
FIFO == (pc = "try" /\ ~put /\ Slot.seq = Expected) => Slot.value = taken + 1
Released == pc = "done" => (head = 2 /\ tail = 2 /\ taken = 2
                           /\ a = Pair(2, 0) /\ b = Pair(3, 0))
Progress == <>Finished
====
