\* ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
\* Use of this source code is governed by a MIT-style
\* license that can be found in the LICENSE file.

---- MODULE SPSC ----
EXTENDS Naturals

\* Send one more word than the ring holds. Zero denotes a cleared slot.
CONSTANT Capacity
Count == Capacity + 1
VARIABLES head, tail, cachedHead, cachedTail, slots, producer, consumer
vars == <<head, tail, cachedHead, cachedTail, slots, producer, consumer>>

Init == /\ head = 0 /\ tail = 0 /\ cachedHead = 0 /\ cachedTail = 0
        /\ slots = [i \in 0..(Capacity - 1) |-> 0]
        /\ producer = "check" /\ consumer = "check"

\* A refused refresh returns to check for another attempt at the same word.
Produce ==
    /\ tail < Count
    /\ UNCHANGED <<head, cachedTail, consumer>>
    /\ \/ /\ producer = "check"
          /\ producer' = IF tail >= cachedHead + Capacity THEN "refresh" ELSE "write"
          /\ UNCHANGED <<tail, cachedHead, slots>>
       \/ /\ producer = "refresh"
          /\ cachedHead' = head
          /\ producer' = IF tail >= head + Capacity THEN "check" ELSE "write"
          /\ UNCHANGED <<tail, slots>>
       \/ /\ producer = "write"
          /\ slots' = [slots EXCEPT ![tail % Capacity] = tail + 1]
          /\ producer' = "publish"
          /\ UNCHANGED <<tail, cachedHead>>
       \/ /\ producer = "publish"
          /\ tail' = tail + 1 /\ producer' = "check"
          /\ UNCHANGED <<cachedHead, slots>>

Consume ==
    /\ head < Count
    /\ UNCHANGED <<tail, cachedHead, producer>>
    /\ \/ /\ consumer = "check"
          /\ consumer' = IF head >= cachedTail THEN "refresh" ELSE "read"
          /\ UNCHANGED <<head, cachedTail, slots>>
       \/ /\ consumer = "refresh"
          /\ cachedTail' = tail
          /\ consumer' = IF head >= tail THEN "check" ELSE "read"
          /\ UNCHANGED <<head, slots>>
       \/ /\ consumer = "read"
          /\ slots' = [slots EXCEPT ![head % Capacity] = 0]
          /\ consumer' = "release"
          /\ UNCHANGED <<head, cachedTail>>
       \/ /\ consumer = "release"
          /\ head' = head + 1 /\ consumer' = "check"
          /\ UNCHANGED <<cachedTail, slots>>

Next == Produce \/ Consume \/ (head = Count /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(Produce) /\ WF_vars(Consume)

\* Each endpoint can take its next step even if its peer stays paused.
CanStep == /\ (tail < Count => ENABLED <<Produce>>_vars)
           /\ (head < Count => ENABLED <<Consume>>_vars)

\* Returning to "check" ends the attempt. Every other local step lowers the bound.
StepsLeft == [check |-> 4, refresh |-> 3, write |-> 2, read |-> 2,
              publish |-> 1, release |-> 1]
Advances(pc) == pc' = "check" \/ StepsLeft[pc'] < StepsLeft[pc]
BoundedAttempt ==
    [][ /\ (Produce => Advances(producer))
        /\ (Consume => Advances(consumer)) ]_vars

CacheBounds == cachedHead <= head /\ head <= cachedTail
               /\ cachedTail <= tail /\ tail <= cachedHead + Capacity
FreeSlot == producer = "write" => tail < cachedHead + Capacity /\ slots[tail % Capacity] = 0
FIFO == consumer = "read" => head < cachedTail /\ slots[head % Capacity] = head + 1
Cleared == consumer = "release" => slots[head % Capacity] = 0

\* A refusal must follow from the cursor sampled by this attempt.
RefusalWitness ==
    [][ /\ (producer = "refresh" /\ producer' = "check" => tail = cachedHead' + Capacity)
        /\ (consumer = "refresh" /\ consumer' = "check" => head = cachedTail') ]_vars
Delivered == <>(head = Count)
====
