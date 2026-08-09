package store_test

import (
	"context"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/store"
)

func TestReset_RemovesEveryAsset(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()

	// Arrange: one stored Asset, so there is something for Reset to remove.
	result, err := store.Import(ctx, pool, []store.AssetWrite{
		{
			AssetID:           "RESET-TEST",
			AssetType:         "SUBSTATION",
			AssetName:         "Reset Test Substation",
			OperationalStatus: "IN_SERVICE",
		},
	})
	if err != nil || !result.Committed {
		t.Fatalf("setup Import() failed: err=%v committed=%v", err, result.Committed)
	}

	// Act
	if err := store.Reset(ctx, pool); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	// Assert
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("count assets: %v", err)
	}
	if count != 0 {
		t.Errorf("assets table has %d rows after Reset(), want 0", count)
	}
}
