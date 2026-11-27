package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/cacapp/backend/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PromptRepository struct {
	pool *pgxpool.Pool
}

func NewPromptRepository(pool *pgxpool.Pool) *PromptRepository {
	return &PromptRepository{pool: pool}
}

func (r *PromptRepository) GetRandomByType(ctx context.Context, actType model.ActivityType) (*model.Prompt, error) {
	const query = `
		SELECT id, type, text, is_active
		FROM prompts
		WHERE type = $1 AND is_active = TRUE
		ORDER BY RANDOM()
		LIMIT 1
	`

	var p model.Prompt
	err := r.pool.QueryRow(ctx, query, actType).Scan(&p.ID, &p.Type, &p.Text, &p.IsActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get random prompt: %w", err)
	}
	return &p, nil
}

func (r *PromptRepository) GetByID(ctx context.Context, id int) (*model.Prompt, error) {
	const query = `
		SELECT id, type, text, is_active
		FROM prompts
		WHERE id = $1
	`

	var p model.Prompt
	err := r.pool.QueryRow(ctx, query, id).Scan(&p.ID, &p.Type, &p.Text, &p.IsActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get prompt by id: %w", err)
	}
	return &p, nil
}
