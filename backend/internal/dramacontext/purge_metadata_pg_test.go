package dramacontext

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestContextDerivativePGBothEraseOrdersKeepFactsAndRemoveBodies(t *testing.T) {
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE context_erasure_metadata_test (id text NOT NULL,payload jsonb,result jsonb,report jsonb,finding jsonb,decision jsonb,package jsonb,receipt jsonb) ON COMMIT DROP`); err != nil {
		t.Fatal(err)
	}
	const secret = "DERIVATIVE_BODY_MUST_NOT_SURVIVE"
	for _, column := range []string{"payload", "result", "report", "finding", "decision", "package", "receipt"} {
		for _, knowledgeFirst := range []bool{false, true} {
			name := column + "/memory-first"
			if knowledgeFirst {
				name = column + "/knowledge-first"
			}
			t.Run(name, func(t *testing.T) {
				if _, err := tx.Exec(ctx, `TRUNCATE context_erasure_metadata_test`); err != nil {
					t.Fatal(err)
				}
				body := `{"memoryPayloadDeleted":false,"knowledgePayloadDeleted":false,"summary":"` + secret + `","nested":{"prompt":"` + secret + `"},"unexpectedMetadata":"` + secret + `"}`
				if _, err := tx.Exec(ctx, `INSERT INTO context_erasure_metadata_test(id,`+column+`) VALUES('original-identity',$1::jsonb)`, body); err != nil {
					t.Fatal(err)
				}
				for _, knowledge := range []bool{knowledgeFirst, !knowledgeFirst} {
					if _, err := tx.Exec(ctx, `UPDATE context_erasure_metadata_test SET `+column+`=`+derivativeMetadataSQL(column, `'stableId',id`, knowledge)); err != nil {
						t.Fatal(err)
					}
				}
				var raw string
				if err := tx.QueryRow(ctx, `SELECT `+column+`::text FROM context_erasure_metadata_test`).Scan(&raw); err != nil {
					t.Fatal(err)
				}
				var value map[string]any
				if json.Unmarshal([]byte(raw), &value) != nil || len(value) != 4 || value["payloadDeleted"] != true || value["memoryPayloadDeleted"] != true || value["knowledgePayloadDeleted"] != true || value["stableId"] != "original-identity" || strings.Contains(raw, secret) {
					t.Fatal("second erasure lost an original deletion fact, identity or reintroduced a body", raw)
				}
			})
		}
	}
}
