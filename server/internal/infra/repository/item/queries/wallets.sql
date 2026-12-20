-- name: CreditWallet :one
-- Adds to the character's balance, opening the wallet on its first credit, and returns the balance after.
INSERT INTO wallets (character_id, balance, created_at, updated_at)
VALUES (sqlc.arg(character_id), sqlc.arg(amount), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (character_id) DO UPDATE SET balance = wallets.balance + EXCLUDED.balance, updated_at = EXCLUDED.updated_at
RETURNING balance;

-- name: DebitWallet :one
-- Takes from the character's balance when it holds that much, and returns the balance after; no row when it doesn't.
UPDATE wallets SET balance = balance - sqlc.arg(amount), updated_at = sqlc.arg(now)
WHERE character_id = sqlc.arg(character_id) AND balance >= sqlc.arg(amount)
RETURNING balance;

-- name: WalletBalance :one
SELECT balance FROM wallets WHERE character_id = $1;

-- name: InsertWalletEvent :one
-- Its id is the wallet's revision: the wallet row's lock orders one character's events, so it only ever grows.
INSERT INTO wallet_events (character_id, delta, balance_after, cause_type, cause_id, occurred_at, created_at, updated_at)
VALUES (sqlc.arg(character_id), sqlc.arg(delta), sqlc.arg(balance_after), sqlc.arg(cause_type), sqlc.narg(cause_id), sqlc.arg(occurred_at), sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: WalletEventByCause :one
-- The change a cause made to the character's wallet, none when that cause hasn't.
SELECT id, delta, balance_after FROM wallet_events
WHERE character_id = sqlc.arg(character_id) AND cause_type = sqlc.arg(cause_type) AND cause_id = sqlc.arg(cause_id);

-- name: WalletRevision :one
-- The id of the character's last wallet event, 0 with none: the revision of the balance a Welcome reads.
SELECT coalesce((SELECT max(id) FROM wallet_events WHERE character_id = $1), 0)::bigint;
