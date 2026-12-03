package runner_test

import (
	"testing"
)

// indexDebt lists index findings kept on purpose. Never add one to silence a new
// failure without saying why it is needed.
var indexDebt = map[string]string{
	"gin:idx_policies_document": "documented for 'which policies grant action X' (008)",
	// DAT-011: trigram indexes for the users list's LOWER(col) LIKE '%x%' filters
	// (user/repository_user.go FindPaginated).
	"gin:idx_users_username_trgm":        "users list username filter",
	"gin:idx_users_email_trgm":           "users list email filter",
	"gin:idx_users_phone_trgm":           "users list phone filter",
	"gin:idx_profiles_first_name_trgm":   "users list name filter",
	"gin:idx_profiles_last_name_trgm":    "users list name filter",
	"gin:idx_profiles_display_name_trgm": "users list name filter",
}

// TestIndexHygiene reads the migrated catalog (DAT-014, DAT-015). It fails on:
//   - a non-unique btree index that is a leading prefix of a non-partial unique
//     index on the same table (the unique one already serves every lookup);
//   - two unique indexes on the same columns;
//   - a GIN index (none has a containment query; add one only with its query);
//   - a "(deleted_at) WHERE deleted_at IS NULL" index (it indexes only NULLs);
//   - a foreign key whose column (for (tenant_id, x) keys: x) leads no usable
//     index, so a parent delete's CASCADE / SET NULL check scans the child.
func TestIndexHygiene(t *testing.T) {
	db := freshMigratedDB(t)

	type finding struct{ Kind, Name, Detail string }
	var findings []finding
	if err := db.Raw(`
WITH idx AS (
  SELECT c.relname AS tbl, i.relname AS name, x.indisunique AS uniq, x.indpred IS NOT NULL AS partial,
         am.amname AS method, x.indexprs IS NOT NULL AS expr,
         (SELECT array_agg(a.attname ORDER BY k.ord) FROM unnest(x.indkey) WITH ORDINALITY k(attnum, ord)
            JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.attnum) AS cols,
         pg_get_expr(x.indpred, x.indrelid) AS pred
  FROM pg_index x
  JOIN pg_class i ON i.oid = x.indexrelid
  JOIN pg_class c ON c.oid = x.indrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_am am ON am.oid = i.relam
  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
)
SELECT 'prefix' AS kind, a.name, a.tbl || ' covered by ' || b.name AS detail
FROM idx a JOIN idx b ON a.tbl = b.tbl AND a.name <> b.name
WHERE NOT a.uniq AND NOT a.partial AND NOT a.expr AND a.method = 'btree'
  AND b.uniq AND NOT b.partial AND NOT b.expr AND b.method = 'btree'
  AND a.cols = b.cols[1:array_length(a.cols, 1)]
UNION ALL
SELECT 'dup-unique', a.name, a.tbl || ' duplicates ' || b.name
FROM idx a JOIN idx b ON a.tbl = b.tbl AND a.name < b.name
WHERE a.uniq AND b.uniq AND NOT a.partial AND NOT b.partial AND NOT a.expr AND NOT b.expr AND a.cols = b.cols
UNION ALL
SELECT 'gin', name, tbl FROM idx WHERE method = 'gin'
UNION ALL
SELECT 'deleted_at', name, tbl FROM idx WHERE cols = ARRAY['deleted_at']::name[] AND pred LIKE '%deleted_at IS NULL%'
UNION ALL
SELECT 'fk', c.conname, t.relname || '.' || l.lead
FROM pg_constraint c
JOIN pg_class t ON t.oid = c.conrelid
JOIN pg_namespace n ON n.oid = t.relnamespace
CROSS JOIN LATERAL (
  SELECT CASE WHEN array_length(c.conkey, 1) = 1 THEN (SELECT attname FROM pg_attribute WHERE attrelid = c.conrelid AND attnum = c.conkey[1])
              ELSE (SELECT a.attname FROM unnest(c.conkey) k JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k
                    WHERE a.attname <> 'tenant_id' LIMIT 1) END AS lead
) l
WHERE c.contype = 'f' AND n.nspname = 'public' AND NOT t.relispartition
  AND NOT EXISTS (
    SELECT 1 FROM pg_index x JOIN pg_attribute a ON a.attrelid = x.indrelid AND a.attnum = x.indkey[0]
    WHERE x.indrelid = c.conrelid AND x.indexprs IS NULL AND a.attname = l.lead
      AND (x.indpred IS NULL OR pg_get_expr(x.indpred, x.indrelid) = '(' || l.lead || ' IS NOT NULL)'))
ORDER BY 1, 2`).Scan(&findings).Error; err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if indexDebt[f.Kind+":"+f.Name] != "" {
			continue
		}
		t.Errorf("%s: %s (%s)", f.Kind, f.Name, f.Detail)
	}
}
