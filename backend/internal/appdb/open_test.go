package appdb

import (
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestConfigurePoolCapsConnections(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://unused/unused")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	configurePool(db)
	if got := db.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("database pool maximum = %d, want 4", got)
	}
}
