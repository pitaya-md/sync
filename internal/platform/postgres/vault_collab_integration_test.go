//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVaultDeleteRemovesCollabState(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()

	var userID, vaultID string
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ('collab-fk@example.com', 'x') RETURNING id`).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vaults (owner_id, name) VALUES ($1, 'v') RETURNING id`, userID).Scan(&vaultID))
	_, err := pool.Exec(ctx, `INSERT INTO collab_documents (vault_id, file_path, update_count) VALUES ($1, 'a.md', 1)`, vaultID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO collab_updates (vault_id, file_path, data) VALUES ($1, 'a.md', '\x00')`, vaultID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `DELETE FROM vaults WHERE id = $1`, vaultID)
	require.NoError(t, err)

	var docs, updates int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM collab_documents WHERE vault_id = $1`, vaultID).Scan(&docs))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM collab_updates WHERE vault_id = $1`, vaultID).Scan(&updates))
	assert.Zero(t, docs)
	assert.Zero(t, updates)
}
