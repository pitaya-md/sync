package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrationURLUsesPgxDriver(t *testing.T) {
	got, err := migrationURL("postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable")
	require.NoError(t, err)
	assert.Equal(t, "pgx5://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable&x-multi-statement=false", got)
}
