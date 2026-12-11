package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}

	err = pool.Ping(ctx)
	for attempts := 1; err != nil && attempts < 30; attempts++ {
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
			err = pool.Ping(ctx)
		}
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) LoadTags(ctx context.Context) ([]*Tag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.name, t.description, t.unit, t.reg_type, t.address, t.scale,
		       a.tag_id IS NOT NULL, a.lo_lo, a.lo, a.hi, a.hi_hi,
		       COALESCE(a.deadband, 0), a.alarm_value
		FROM tags AS t
		LEFT JOIN alarm_limits AS a ON a.tag_id = t.id
		ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []*Tag
	for rows.Next() {
		var tag Tag
		var limits Limits
		var hasLimits bool
		err := rows.Scan(
			&tag.ID, &tag.Name, &tag.Description, &tag.Unit, &tag.RegType, &tag.Address, &tag.Scale,
			&hasLimits, &limits.LoLo, &limits.Lo, &limits.Hi, &limits.HiHi,
			&limits.Deadband, &limits.AlarmValue,
		)
		if err != nil {
			return nil, err
		}
		if hasLimits {
			tag.Limits = &limits
		}
		tags = append(tags, &tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tags, nil
}

func (s *Store) SaveSamples(ctx context.Context, ts time.Time, samples []Sample) error {
	if len(samples) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, sample := range samples {
		batch.Queue(`INSERT INTO measurements (time, tag_id, value) VALUES ($1, $2, $3)`,
			ts, sample.Tag.ID, sample.Value)
	}
	return s.pool.SendBatch(ctx, batch).Close()
}

func (s *Store) SaveEvent(ctx context.Context, ts time.Time, t *Tag, st State, v float64, msg string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO events (time, tag_id, state, value, message)
		VALUES ($1, $2, $3, $4, $5)`, ts, t.ID, string(st), v, msg)
	return err
}
