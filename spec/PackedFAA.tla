\* ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
\* Use of this source code is governed by a MIT-style
\* license that can be found in the LICENSE file.

---- MODULE PackedFAA ----
EXTENDS Naturals, Sequences, FiniteSets

\* At capacity two, both producers claimed tickets before publishing.
\* Both consumers saw tail = 2 and claimed too. At least one worker runs.
\* The rest can stay paused. Producer IDs double as payloads, including zero.
Writers == {0, 1}
Readers == {2, 3}
Workers == Writers \cup Readers
Pair(tag, word) == [seq |-> tag, value |-> word]
VARIABLES slots, head, pc, pos, sent, taken
vars == <<slots, head, pc, pos, sent, taken>>

Init == /\ slots = [i \in 0..1 |-> Pair(i, 0)] /\ head = 2
        /\ pc \in [Workers -> {"scan", "paused"}]
        /\ \E w \in Workers : pc[w] = "scan"
        /\ pos = [w \in Workers |-> 0]
        /\ sent = <<>> /\ taken = <<>>

\* Only positions 0 and 1 are reachable. A scan for either ticket skips
\* position zero exactly when its tag has passed the requested phase.
Phase(w) == IF w \in Writers THEN 0 ELSE 1
Scan(w) ==
    LET p == IF slots[0].seq > Phase(w) THEN 1 ELSE 0
        empty == w \in Readers /\ slots[p].seq <= p
    IN /\ pc[w] = "scan"
       /\ pos' = [pos EXCEPT ![w] = p]
       /\ pc' = [pc EXCEPT ![w] = IF empty THEN "rollback" ELSE "cas"]
       /\ UNCHANGED <<slots, head, sent, taken>>

\* A peer can win between the scan and the pair CAS. Tags cannot repeat
\* here, so a matching tag also identifies the observed word.
Swap(w) ==
    LET p == pos[w]
        put == w \in Writers
        won == slots[p].seq = p + Phase(w)
        replacement == IF put THEN Pair(p + 1, w) ELSE Pair(p + 4, 0)
    IN /\ pc[w] = "cas"
       /\ pc' = [pc EXCEPT ![w] = IF won THEN "done" ELSE "scan"]
       /\ slots' = IF won THEN [slots EXCEPT ![p] = replacement] ELSE slots
       /\ sent' = IF won /\ put THEN Append(sent, w) ELSE sent
       /\ taken' = IF won /\ ~put THEN Append(taken, slots[p].value) ELSE taken
       /\ UNCHANGED <<head, pos>>

Rollback(w) ==
    /\ pc[w] = "rollback" /\ head' = head - 1
    /\ pc' = [pc EXCEPT ![w] = "done"]
    /\ UNCHANGED <<slots, pos, sent, taken>>

Finished == \A w \in Workers : pc[w] \in {"paused", "done"}
Work == \E w \in Workers : Scan(w) \/ Swap(w) \/ Rollback(w)
Next == Work \/ (Finished /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(Work)

Published ==
    LET done == {w \in Writers : pc[w] = "done"}
    IN /\ Len(sent) = Cardinality(done)
       /\ {sent[i] : i \in DOMAIN sent} = done
FIFO == Len(taken) <= Len(sent) /\ taken = SubSeq(sent, 1, Len(taken))
Conserved == \A p \in 0..1 :
    slots[p] = (IF p < Len(taken) THEN Pair(p + 4, 0)
                ELSE IF p < Len(sent) THEN Pair(p + 1, sent[p + 1])
                ELSE Pair(p, 0))
Claims == head = Len(taken) + Cardinality({w \in Readers : pc[w] # "done"})
\* A producer can publish after the empty observation but before rollback.
EmptyWitness == [][(\E w \in Readers : pc[w] = "scan" /\ pc'[w] = "rollback")
                   => Len(sent) = Len(taken)]_vars
Progress == <>Finished
====
