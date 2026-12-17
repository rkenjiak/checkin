package store

import (
	"context"
	"database/sql"
	"sync/atomic"

	"checkin/internal/store/db"
)

// ComContador faz o Store somar em n cada comando enviado ao banco. Serve aos
// testes que garantem o orçamento de consultas por página (RNF-04: Hoje com
// ≤ 3 consultas e zero N+1).
func (s *Store) ComContador(n *atomic.Int64) *Store {
	s.q = db.New(dbContado{base: s.db, n: n})
	return s
}

type dbContado struct {
	base db.DBTX
	n    *atomic.Int64
}

func (d dbContado) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	d.n.Add(1)
	return d.base.ExecContext(ctx, q, args...)
}

func (d dbContado) PrepareContext(ctx context.Context, q string) (*sql.Stmt, error) {
	d.n.Add(1)
	return d.base.PrepareContext(ctx, q)
}

func (d dbContado) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	d.n.Add(1)
	return d.base.QueryContext(ctx, q, args...)
}

func (d dbContado) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	d.n.Add(1)
	return d.base.QueryRowContext(ctx, q, args...)
}
