-- name: InsertStoredSecret :exec
INSERT INTO stored_secrets (engine_name, reference) VALUES (@engine_name, @reference);

-- name: MarkStoredSecretReferenced :execrows
UPDATE stored_secrets SET referenced = true
WHERE engine_name = @engine_name AND reference = @reference AND NOT referenced;

-- name: ListUnreferencedStoredSecrets :many
SELECT engine_name, reference, written_at
FROM stored_secrets
WHERE NOT referenced
  AND written_at < now() - @min_age::interval
  AND (written_at, engine_name, reference) > (@after_written_at::timestamptz, @after_engine_name::text, @after_reference::text)
ORDER BY written_at, engine_name, reference
LIMIT @max_rows;

-- name: LockUnreferencedStoredSecret :one
SELECT engine_name, reference
FROM stored_secrets
WHERE engine_name = @engine_name AND reference = @reference AND NOT referenced
FOR UPDATE SKIP LOCKED;

-- name: DeleteStoredSecret :exec
DELETE FROM stored_secrets WHERE engine_name = @engine_name AND reference = @reference;
