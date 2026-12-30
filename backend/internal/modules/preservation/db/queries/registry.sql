-- name: LockRegistryShared :exec
SELECT pg_advisory_xact_lock_shared(hashtextextended('preservation.hold_registry', 0));

-- name: LockRegistryExclusive :exec
SELECT pg_advisory_xact_lock(hashtextextended('preservation.hold_registry', 0));
