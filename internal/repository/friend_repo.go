package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/cacapp/backend/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FriendRepository struct {
	pool *pgxpool.Pool
}

func NewFriendRepository(pool *pgxpool.Pool) *FriendRepository {
	return &FriendRepository{pool: pool}
}

func (r *FriendRepository) GetBetween(ctx context.Context, userA, userB uuid.UUID) (*model.Friendship, error) {
	const query = `
		SELECT id, requester_id, addressee_id, status, created_at, updated_at
		FROM friendships
		WHERE LEAST(requester_id, addressee_id) = LEAST($1::uuid, $2::uuid)
		  AND GREATEST(requester_id, addressee_id) = GREATEST($1::uuid, $2::uuid)
	`

	var f model.Friendship
	err := r.pool.QueryRow(ctx, query, userA, userB).Scan(
		&f.ID, &f.RequesterID, &f.AddresseeID, &f.Status, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get friendship between: %w", err)
	}
	f.CreatedAt = f.CreatedAt.UTC()
	f.UpdatedAt = f.UpdatedAt.UTC()
	return &f, nil
}

func (r *FriendRepository) GetProfileStatus(ctx context.Context, viewerID, targetID uuid.UUID) (model.ProfileFriendshipStatus, error) {
	if viewerID == targetID {
		return model.ProfileFriendshipNone, nil
	}

	f, err := r.GetBetween(ctx, viewerID, targetID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return model.ProfileFriendshipNone, nil
		}
		return model.ProfileFriendshipNone, err
	}

	switch f.Status {
	case model.FriendshipAccepted:
		return model.ProfileFriendshipFriends, nil
	case model.FriendshipPending:
		if f.RequesterID == viewerID {
			return model.ProfileFriendshipPendingSent, nil
		}
		return model.ProfileFriendshipPendingReceived, nil
	default:
		return model.ProfileFriendshipNone, nil
	}
}

// CreateOrReopenRequest creates a new PENDING friend request, or reopens a previously REJECTED pair.
func (r *FriendRepository) CreateOrReopenRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (*model.Friendship, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx friend request: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing model.Friendship
	err = tx.QueryRow(ctx, `
		SELECT id, requester_id, addressee_id, status, created_at, updated_at
		FROM friendships
		WHERE LEAST(requester_id, addressee_id) = LEAST($1::uuid, $2::uuid)
		  AND GREATEST(requester_id, addressee_id) = GREATEST($1::uuid, $2::uuid)
		FOR UPDATE
	`, requesterID, addresseeID).Scan(
		&existing.ID, &existing.RequesterID, &existing.AddresseeID,
		&existing.Status, &existing.CreatedAt, &existing.UpdatedAt,
	)

	var result model.Friendship
	switch {
	case err == nil:
		switch existing.Status {
		case model.FriendshipAccepted:
			return nil, model.NewConflictError("ALREADY_FRIENDS", "You are already friends with this user")
		case model.FriendshipPending:
			return nil, model.NewConflictError("REQUEST_ALREADY_PENDING", "A friend request is already pending between you and this user")
		case model.FriendshipRejected:
			err = tx.QueryRow(ctx, `
				UPDATE friendships
				SET requester_id = $1, addressee_id = $2, status = 'PENDING', updated_at = NOW()
				WHERE id = $3
				RETURNING id, requester_id, addressee_id, status, created_at, updated_at
			`, requesterID, addresseeID, existing.ID).Scan(
				&result.ID, &result.RequesterID, &result.AddresseeID,
				&result.Status, &result.CreatedAt, &result.UpdatedAt,
			)
			if err != nil {
				return nil, fmt.Errorf("reopen rejected friendship: %w", err)
			}
		}
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `
			INSERT INTO friendships (requester_id, addressee_id, status)
			VALUES ($1, $2, 'PENDING')
			RETURNING id, requester_id, addressee_id, status, created_at, updated_at
		`, requesterID, addresseeID).Scan(
			&result.ID, &result.RequesterID, &result.AddresseeID,
			&result.Status, &result.CreatedAt, &result.UpdatedAt,
		)
		if err != nil {
			if _, ok := isUniqueViolation(err); ok {
				return nil, model.NewConflictError("REQUEST_ALREADY_PENDING", "A friend request already exists between these users")
			}
			return nil, fmt.Errorf("insert friend request: %w", err)
		}
	default:
		return nil, fmt.Errorf("query existing friendship: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx friend request: %w", err)
	}

	result.CreatedAt = result.CreatedAt.UTC()
	result.UpdatedAt = result.UpdatedAt.UTC()
	return &result, nil
}

func (r *FriendRepository) RespondToRequest(ctx context.Context, requestID, addresseeID uuid.UUID, newStatus model.FriendshipStatus) (*model.Friendship, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx respond friend request: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current model.Friendship
	err = tx.QueryRow(ctx, `
		SELECT id, requester_id, addressee_id, status, created_at, updated_at
		FROM friendships
		WHERE id = $1
		FOR UPDATE
	`, requestID).Scan(
		&current.ID, &current.RequesterID, &current.AddresseeID,
		&current.Status, &current.CreatedAt, &current.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("lookup friend request: %w", err)
	}

	if current.AddresseeID != addresseeID {
		return nil, model.NewForbiddenError("FORBIDDEN", "Only the recipient can respond to this friend request")
	}

	if current.Status != model.FriendshipPending {
		return nil, model.NewConflictError("REQUEST_NOT_PENDING", "This friend request has already been processed")
	}

	var updated model.Friendship
	err = tx.QueryRow(ctx, `
		UPDATE friendships
		SET status = $1, updated_at = NOW()
		WHERE id = $2
		RETURNING id, requester_id, addressee_id, status, created_at, updated_at
	`, newStatus, requestID).Scan(
		&updated.ID, &updated.RequesterID, &updated.AddresseeID,
		&updated.Status, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update friend request status: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx respond friend request: %w", err)
	}

	updated.CreatedAt = updated.CreatedAt.UTC()
	updated.UpdatedAt = updated.UpdatedAt.UTC()
	return &updated, nil
}

func (r *FriendRepository) ListAcceptedFriends(ctx context.Context, userID uuid.UUID) ([]model.FriendSummary, error) {
	const query = `
		SELECT u.id, u.username, u.poop_count, u.sex_count, f.updated_at
		FROM friendships f
		JOIN users u ON u.id = CASE
		    WHEN f.requester_id = $1 THEN f.addressee_id
		    ELSE f.requester_id
		END
		WHERE f.status = 'ACCEPTED'
		  AND (f.requester_id = $1 OR f.addressee_id = $1)
		  AND NOT EXISTS (
		      SELECT 1 FROM user_blocks ub
		      WHERE (ub.blocker_id = $1 AND ub.blocked_id = u.id)
		         OR (ub.blocker_id = u.id AND ub.blocked_id = $1)
		  )
		ORDER BY LOWER(u.username) ASC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list accepted friends: %w", err)
	}
	defer rows.Close()

	friends := make([]model.FriendSummary, 0)
	for rows.Next() {
		var f model.FriendSummary
		if err := rows.Scan(&f.ID, &f.Username, &f.PoopCount, &f.SexCount, &f.FriendsSince); err != nil {
			return nil, fmt.Errorf("scan friend summary: %w", err)
		}
		f.FriendsSince = f.FriendsSince.UTC()
		friends = append(friends, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate friends: %w", err)
	}
	return friends, nil
}

func (r *FriendRepository) ListPendingReceivedRequests(ctx context.Context, userID uuid.UUID) ([]model.FriendRequestItem, error) {
	const query = `
		SELECT f.id, u.id, u.username, u.poop_count, u.sex_count, f.status, f.created_at
		FROM friendships f
		JOIN users u ON u.id = f.requester_id
		WHERE f.addressee_id = $1
		  AND f.status = 'PENDING'
		  AND NOT EXISTS (
		      SELECT 1 FROM user_blocks ub
		      WHERE (ub.blocker_id = $1 AND ub.blocked_id = u.id)
		         OR (ub.blocker_id = u.id AND ub.blocked_id = $1)
		  )
		ORDER BY f.created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list pending received requests: %w", err)
	}
	defer rows.Close()

	items := make([]model.FriendRequestItem, 0)
	for rows.Next() {
		var item model.FriendRequestItem
		if err := rows.Scan(
			&item.ID,
			&item.Requester.ID,
			&item.Requester.Username,
			&item.Requester.PoopCount,
			&item.Requester.SexCount,
			&item.Status,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan friend request item: %w", err)
		}
		item.CreatedAt = item.CreatedAt.UTC()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate friend request items: %w", err)
	}
	return items, nil
}

func (r *FriendRepository) DeleteFriendship(ctx context.Context, userID, friendID uuid.UUID) (bool, error) {
	const query = `
		DELETE FROM friendships
		WHERE LEAST(requester_id, addressee_id) = LEAST($1::uuid, $2::uuid)
		  AND GREATEST(requester_id, addressee_id) = GREATEST($1::uuid, $2::uuid)
		  AND status = 'ACCEPTED'
	`

	tag, err := r.pool.Exec(ctx, query, userID, friendID)
	if err != nil {
		return false, fmt.Errorf("delete friendship: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
