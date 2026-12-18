-- The key hashes a prefix and the three parts, so no other lock shares it.
-- name: LockRequest :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'request:' || sqlc.arg(caller_id)::uuid::text || ':' || sqlc.arg(method)::text || ':' || sqlc.arg(request_id)::uuid::text, 0));

-- An expired record counts as absent.
-- name: FindRequest :one
SELECT request_hash, response
FROM request.request
WHERE caller_id = @caller_id AND method = @method AND request_id = @request_id AND expires_at > now();

-- An expired record of the same key is replaced. A live one stays, and no row changes.
-- name: CreateRequest :exec
INSERT INTO request.request (caller_id, method, request_id, request_hash, response, expires_at)
VALUES (@caller_id, @method, @request_id, @request_hash, @response, now() + interval '24 hours')
ON CONFLICT (caller_id, method, request_id) DO UPDATE SET
    id = uuidv7(),
    created_at = now(),
    updated_at = now(),
    request_hash = EXCLUDED.request_hash,
    response = EXCLUDED.response,
    expires_at = EXCLUDED.expires_at
WHERE request.request.expires_at <= now();

-- name: DeleteExpiredRequests :exec
DELETE FROM request.request
WHERE id IN (
    SELECT r.id
    FROM request.request AS r
    WHERE r.expires_at <= now()
    ORDER BY r.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);
