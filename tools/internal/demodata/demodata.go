package demodata

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
)

//go:embed demo_data.sql
var demoDataSQL string

func Reset(ctx context.Context, db *postgres.DB) error {
	if err := db.Exec(ctx, demoDataSQL); err != nil {
		return fmt.Errorf("reset demo data: %w", err)
	}
	return nil
}
