\* ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
\* Use of this source code is governed by a MIT-style
\* license that can be found in the LICENSE file.

---- MODULE PackedFAA ----
EXTENDS Naturals, Sequences, FiniteSets

\* Capacity two. All producers passed admission before any claimed.
\* After base publications, two producers and two consumers hold tickets.
\* Producer IDs double as payloads, including zero.
Ring == 4
Writers == {0, 1}
Readers == {2, 3}
Workers == Writers \cup Readers
Pair(tag, word) == [seq |-> tag, value |-> word]
VARIABLES base, slots, head, tail, pc, pos, sent, taken
vars == <<base, slots, head, tail, pc, pos, sent, taken>>

Init == /\ base \in 0..Ring
        /\ sent = SubSeq(<<2, 3, 4, 5>>, 1, base) /\ taken = <<>>
        /\ slots = [i \in 0..(Ring - 1) |->
                       IF i < base THEN Pair(i + 1, sent[i + 1]) ELSE Pair(i, 0)]
        /\ head = 2 /\ tail = base + 2
        /\ pc \in [Workers -> {"scan", "paused"}]
        /\ \E w \in Workers : pc[w] = "scan"
        /\ pos = [w \in Workers |-> 0]

\* Each side has two tickets. Skip the first position only when its tag
\* has passed the requested phase. Keep absolute positions across reuse.
Phase(w) == IF w \in Writers THEN 0 ELSE 1
Scan(w) ==
    LET first == IF w \in Writers THEN base ELSE 0
        p == IF slots[first % Ring].seq > first + Phase(w) THEN first + 1 ELSE first
        blocked == slots[p % Ring].seq < p + Phase(w)
    IN /\ pc[w] = "scan"
       /\ pos' = [pos EXCEPT ![w] = p]
       /\ pc' = [pc EXCEPT ![w] = IF blocked THEN "rollback" ELSE "cas"]
       /\ UNCHANGED <<base, slots, head, tail, sent, taken>>

\* A peer can win between scan and CAS. A tag uniquely identifies the
\* observed word even if the physical slot has since been reused.
Swap(w) ==
    LET p == pos[w]
        i == p % Ring
        put == w \in Writers
        won == slots[i].seq = p + Phase(w)
        replacement == IF put THEN Pair(p + 1, w) ELSE Pair(p + Ring, 0)
    IN /\ pc[w] = "cas"
       /\ pc' = [pc EXCEPT ![w] = IF won THEN "done" ELSE "scan"]
       /\ slots' = IF won THEN [slots EXCEPT ![i] = replacement] ELSE slots
       /\ sent' = IF won /\ put THEN Append(sent, w) ELSE sent
       /\ taken' = IF won /\ ~put THEN Append(taken, slots[i].value) ELSE taken
       /\ UNCHANGED <<base, head, tail, pos>>

Rollback(w) ==
    /\ pc[w] = "rollback"
    /\ head' = IF w \in Readers THEN head - 1 ELSE head
    /\ tail' = IF w \in Writers THEN tail - 1 ELSE tail
    /\ pc' = [pc EXCEPT ![w] = "refused"]
    /\ UNCHANGED <<base, slots, pos, sent, taken>>

Finished == \A w \in Workers : pc[w] \in {"paused", "done", "refused"}
Work == \E w \in Workers : Scan(w) \/ Swap(w) \/ Rollback(w)
Next == Work \/ (Finished /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(Work)

Transfers ==
    LET done == {w \in Writers : pc[w] = "done"}
    IN /\ Len(sent) = base + Cardinality(done)
       /\ {sent[i] : i \in (base + 1)..Len(sent)} = done
       /\ Len(taken) = Cardinality({w \in Readers : pc[w] = "done"})
FIFO == Len(taken) <= Len(sent) /\ taken = SubSeq(sent, 1, Len(taken))
Conserved == \A i \in 0..(Ring - 1) :
    LET p == IF i < Len(taken) THEN i + Ring ELSE i
    IN slots[i] = (IF p < Len(sent) THEN Pair(p + 1, sent[p + 1]) ELSE Pair(p, 0))

Pending(group) == Cardinality({w \in group : pc[w] \notin {"done", "refused"}})
Claims == /\ head = Len(taken) + Pending(Readers)
          /\ tail = Len(sent) + Pending(Writers)

\* The ring can change between the deciding scan and the counter rollback.
RefusalWitness ==
    [][ \A w \in Workers : (pc[w] # "rollback" /\ pc'[w] = "rollback") =>
          /\ pc[w] = "scan"
          /\ Len(sent) - Len(taken) = (IF w \in Writers THEN Ring ELSE 0) ]_vars
Progress == <>Finished
====
