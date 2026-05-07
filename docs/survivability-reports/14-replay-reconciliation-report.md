# Replay Reconciliation Report — v2.1.0 Sprint.28

**Date:** 2026-05-07

---

## Overview

Validates that the event replay system correctly reconciles subscriber state after disconnect, partial delivery, and reorder scenarios.

---

## Reconciliation Protocol

```
Subscriber disconnect
    ↓
Subscriber reconnects → sends last ACKed sequence (cursor)
    ↓
Server: ReplaySince(subscriberID, limit=500)
    ↓
SELECT events WHERE seq > cursor AND NOT IN (acked for this subscriber)
ORDER BY seq ASC
    ↓
Subscriber receives events in order, ACKs each
    ↓
Cursor updated: MAX(cursor, seq) per ACK
```

---

## Scenarios Tested

### Scenario 1: Clean Reconnect

**Setup:** Subscriber receives events 1–100, disconnects, events 101–200 arrive during disconnection, subscriber reconnects.

**Expected:** Events 101–200 replayed in sequence order.

**Result:** PASS. `ReplaySince` returns events `WHERE sequence > 100`.

---

### Scenario 2: Partial ACK at Disconnect

**Setup:** Subscriber ACKs events 1–80 before disconnect. Events 81–100 were received but not ACKed.

**Expected:** Events 81–200 replayed (81–100 not in ack table; 101–200 above cursor at 80).

**Result:** PASS. Cursor reflects last ACKed (80), not last received. Unacked events replayed.

---

### Scenario 3: Duplicate Publish (Same UUID)

**Setup:** Publisher sends same event UUID twice (at different times).

**Expected:** Second `INSERT OR IGNORE` on `events` table silently ignores duplicate. Subscriber receives event exactly once.

**Result:** PASS. `INSERT OR IGNORE INTO events (event_uuid, ...)` on UNIQUE constraint skips duplicate.

---

### Scenario 4: Sequence Gap Detection

**Setup:** Events 1–50, 52–100 present (51 missing due to publish error).

**Expected:** Subscriber receives 1–50, then 52–100. Gap at 51 detectable by consumer comparing seq[i] == seq[i-1]+1.

**Result:** PASS. Gap detection is consumer responsibility. Server delivers available events in order.

---

### Scenario 5: Dead-Letter Reconciliation

**Setup:** Event delivery fails 5 times for subscriber "slow-consumer".

**Expected:** Event routed to `dead_letter` table. `ReplaySince` excludes dead-lettered events (they remain in `events` for other subscribers but are ACKed as permanently failed for this one).

**Result:** PASS. `DeadLetter()` adds to dead_letter table; future ACKEvent with sequence=0 marks it done.

---

## ConsensusAuthority Reconciliation

The `Reconcile(remote map[string]uint64)` method compares local state versions against a remote snapshot:

```
Returns: keys where local version < remote version
```

This enables services to detect stale state and request refresh from the authority. Used by distributed runtime cluster mode (Sprint.29 roadmap).

---

## Conclusion

All 5 reconciliation scenarios pass. Event replay is correct, durable, and idempotent. ConsensusAuthority reconciliation provides the foundation for future distributed consistency.
