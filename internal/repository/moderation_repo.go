package repository

import (
	"context"
	"fmt"

	"github.com/cacapp/backend/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ModerationRepository struct {
	pool *pgxpool.Pool
}

func NewModerationRepository(pool *pgxpool.Pool) *ModerationRepository {
	return &ModerationRepository{pool: pool}
}

func (r *ModerationRepository) CreatePostReport(ctx context.Context, postID, reporterID uuid.UUID, reason model.ReportReason) (*model.PostReport, error) {
	const query = `
		INSERT INTO post_reports (post_id, reporter_id, reason)
		VALUES ($1, $2, $3)
		RETURNING id, post_id, reporter_id, reason, created_at
	`

	var rep model.PostReport
	err := r.pool.QueryRow(ctx, query, postID, reporterID, reason).Scan(
		&rep.ID, &rep.PostID, &rep.ReporterID, &rep.Reason, &rep.CreatedAt,
	)
	if err != nil {
		if _, ok := isUniqueViolation(err); ok {
			return nil, model.ErrAlreadyReported
		}
		return nil, fmt.Errorf("create post report: %w", err)
	}
	rep.CreatedAt = rep.CreatedAt.UTC()
	return &rep, nil
}

// BlockUserAtomic inserts a block record and removes any existing friendship/request between both users.
func (r *ModerationRepository) BlockUserAtomic(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx block user: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id)
		VALUES ($1, $2)
		ON CONFLICT (blocker_id, blocked_id) DO NOTHING
	`, blockerID, blockedID)
	if err != nil {
		return fmt.Errorf("insert user block: %w", err)
	}

	_, err = tx.Exec(ctx, `
		DELETE FROM friendships
		WHERE LEAST(requester_id, addressee_id) = LEAST($1::uuid, $2::uuid)
		  AND GREATEST(requester_id, addressee_id) = GREATEST($1::uuid, $2::uuid)
	`, blockerID, blockedID)
	if err != nil {
		return fmt.Errorf("remove friendships on block: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx block user: %w", err)
	}
	return nil
}

func (r *ModerationRepository) IsBlockedEitherWay(ctx context.Context, userA, userB uuid.UUID) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2)
			   OR (blocker_id = $2 AND blocked_id = $1)
		)
	`
	var blocked bool
	if err := r.pool.QueryRow(ctx, query, userA, userB).Scan(&blocked); err != nil {
		return false, fmt.Errorf("check block status: %w", err)
	}
	return blocked, nil
}
