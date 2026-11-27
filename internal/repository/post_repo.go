package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cacapp/backend/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostRepository struct {
	pool *pgxpool.Pool
}

func NewPostRepository(pool *pgxpool.Pool) *PostRepository {
	return &PostRepository{pool: pool}
}

// CreateAtomic inserts a new post and increments the user's poop_count or sex_count in one SQL transaction.
func (r *PostRepository) CreateAtomic(
	ctx context.Context,
	userID uuid.UUID,
	actType model.ActivityType,
	promptID *int,
	answer *string,
	isPublic bool,
) (*model.CreatePostResponse, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx create post: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertPostQuery = `
		INSERT INTO posts (user_id, type, prompt_id, answer, is_public)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, type, prompt_id, answer, is_public, likes_count, created_at
	`

	var post model.Post
	err = tx.QueryRow(ctx, insertPostQuery, userID, actType, promptID, answer, isPublic).Scan(
		&post.ID, &post.UserID, &post.Type, &post.PromptID, &post.Answer,
		&post.IsPublic, &post.LikesCount, &post.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert post: %w", err)
	}
	post.CreatedAt = post.CreatedAt.UTC()

	var updateCounterQuery string
	if actType == model.ActivityPoop {
		updateCounterQuery = `
			UPDATE users
			SET poop_count = poop_count + 1
			WHERE id = $1
			RETURNING username, poop_count, sex_count
		`
	} else {
		updateCounterQuery = `
			UPDATE users
			SET sex_count = sex_count + 1
			WHERE id = $1
			RETURNING username, poop_count, sex_count
		`
	}

	var username string
	var poopCount, sexCount int
	if err := tx.QueryRow(ctx, updateCounterQuery, userID).Scan(&username, &poopCount, &sexCount); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("increment user counter: %w", err)
	}

	post.Author = &model.PostAuthor{
		ID:       userID,
		Username: username,
	}

	if post.PromptID != nil {
		var promptText string
		if err := tx.QueryRow(ctx, `SELECT text FROM prompts WHERE id = $1`, *post.PromptID).Scan(&promptText); err == nil {
			post.PromptText = &promptText
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx create post: %w", err)
	}

	return &model.CreatePostResponse{
		Post:      post,
		PoopCount: poopCount,
		SexCount:  sexCount,
	}, nil
}

// ToggleLikeAtomic atomically toggles a like on a public active post and updates posts.likes_count.
func (r *PostRepository) ToggleLikeAtomic(ctx context.Context, postID, userID uuid.UUID) (*model.LikeResponse, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx toggle like: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var authorID uuid.UUID
	var isPublic bool
	var deletedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT user_id, is_public, deleted_at
		FROM posts
		WHERE id = $1
		FOR UPDATE
	`, postID).Scan(&authorID, &isPublic, &deletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("lock post for like: %w", err)
	}

	if deletedAt != nil || !isPublic {
		return nil, model.ErrNotFound
	}

	var blocked bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2)
			   OR (blocker_id = $2 AND blocked_id = $1)
		)
	`, userID, authorID).Scan(&blocked)
	if err != nil {
		return nil, fmt.Errorf("check block before like: %w", err)
	}
	if blocked {
		return nil, model.ErrNotFound
	}

	tag, err := tx.Exec(ctx, `DELETE FROM post_likes WHERE post_id = $1 AND user_id = $2`, postID, userID)
	if err != nil {
		return nil, fmt.Errorf("delete existing like: %w", err)
	}

	var likesCount int
	var likedByMe bool
	if tag.RowsAffected() > 0 {
		err = tx.QueryRow(ctx, `
			UPDATE posts
			SET likes_count = GREATEST(likes_count - 1, 0)
			WHERE id = $1
			RETURNING likes_count
		`, postID).Scan(&likesCount)
		if err != nil {
			return nil, fmt.Errorf("decrement likes count: %w", err)
		}
		likedByMe = false
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO post_likes (post_id, user_id) VALUES ($1, $2)`, postID, userID)
		if err != nil {
			return nil, fmt.Errorf("insert like: %w", err)
		}
		err = tx.QueryRow(ctx, `
			UPDATE posts
			SET likes_count = likes_count + 1
			WHERE id = $1
			RETURNING likes_count
		`, postID).Scan(&likesCount)
		if err != nil {
			return nil, fmt.Errorf("increment likes count: %w", err)
		}
		likedByMe = true
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx toggle like: %w", err)
	}

	return &model.LikeResponse{
		LikesCount: likesCount,
		LikedByMe:  likedByMe,
	}, nil
}

// SoftDelete marks a post as deleted (deleted_at = NOW()) without affecting historical user counts.
func (r *PostRepository) SoftDelete(ctx context.Context, postID, actorID uuid.UUID) error {
	var ownerID uuid.UUID
	var deletedAt *time.Time
	err := r.pool.QueryRow(ctx, `SELECT user_id, deleted_at FROM posts WHERE id = $1`, postID).Scan(&ownerID, &deletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		return fmt.Errorf("lookup post for delete: %w", err)
	}
	if deletedAt != nil {
		return model.ErrNotFound
	}
	if ownerID != actorID {
		return model.NewForbiddenError("FORBIDDEN", "You can only delete your own posts")
	}

	_, err = r.pool.Exec(ctx, `
		UPDATE posts
		SET deleted_at = NOW()
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`, postID, actorID)
	if err != nil {
		return fmt.Errorf("soft delete post: %w", err)
	}
	return nil
}

func (r *PostRepository) GetByID(ctx context.Context, postID uuid.UUID) (*model.Post, error) {
	const query = `
		SELECT p.id, p.user_id, u.username, p.type, p.prompt_id, pr.text, p.answer, p.is_public, p.likes_count, p.created_at, p.deleted_at
		FROM posts p
		JOIN users u ON u.id = p.user_id
		LEFT JOIN prompts pr ON pr.id = p.prompt_id
		WHERE p.id = $1
	`

	var post model.Post
	var username string
	err := r.pool.QueryRow(ctx, query, postID).Scan(
		&post.ID, &post.UserID, &username, &post.Type, &post.PromptID,
		&post.PromptText, &post.Answer, &post.IsPublic, &post.LikesCount,
		&post.CreatedAt, &post.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get post by id: %w", err)
	}
	post.Author = &model.PostAuthor{ID: post.UserID, Username: username}
	post.CreatedAt = post.CreatedAt.UTC()
	return &post, nil
}

// GetFeed retrieves public posts with cursor pagination (?cursor=<post_id>&limit=20).
// Guest mode returns viral/recent posts. Authenticated mode blends friends' posts with viral posts,
// excludes blocked users, and populates liked_by_me.
func (r *PostRepository) GetFeed(ctx context.Context, viewerID *uuid.UUID, cursor *uuid.UUID, limit int) (*model.PaginatedPostsResponse, error) {
	fetchLimit := limit + 1

	var rows pgx.Rows
	var err error

	if viewerID == nil {
		const guestQuery = `
			SELECT p.id, p.user_id, u.username, p.type, p.prompt_id, pr.text,
			       p.answer, p.is_public, p.likes_count, FALSE AS liked_by_me, p.created_at
			FROM posts p
			JOIN users u ON u.id = p.user_id
			LEFT JOIN prompts pr ON pr.id = p.prompt_id
			WHERE p.is_public = TRUE
			  AND p.deleted_at IS NULL
			  AND (
			      $1::uuid IS NULL
			      OR (p.likes_count, p.created_at, p.id) < (
			          SELECT c.likes_count, c.created_at, c.id
			          FROM posts c
			          WHERE c.id = $1 AND c.is_public = TRUE AND c.deleted_at IS NULL
			      )
			  )
			ORDER BY p.likes_count DESC, p.created_at DESC, p.id DESC
			LIMIT $2
		`
		rows, err = r.pool.Query(ctx, guestQuery, cursor, fetchLimit)
	} else {
		const authQuery = `
			WITH accepted_friends AS (
				SELECT CASE
				           WHEN requester_id = $1 THEN addressee_id
				           ELSE requester_id
				       END AS friend_id
				FROM friendships
				WHERE status = 'ACCEPTED'
				  AND (requester_id = $1 OR addressee_id = $1)
			),
			ranked AS (
				SELECT p.id,
				       p.user_id,
				       u.username,
				       p.type,
				       p.prompt_id,
				       pr.text AS prompt_text,
				       p.answer,
				       p.is_public,
				       p.likes_count,
				       EXISTS (
				           SELECT 1 FROM post_likes pl
				           WHERE pl.post_id = p.id AND pl.user_id = $1
				       ) AS liked_by_me,
				       p.created_at,
				       (p.likes_count + CASE WHEN af.friend_id IS NOT NULL THEN 50 ELSE 0 END) AS feed_score
				FROM posts p
				JOIN users u ON u.id = p.user_id
				LEFT JOIN prompts pr ON pr.id = p.prompt_id
				LEFT JOIN accepted_friends af ON af.friend_id = p.user_id
				WHERE p.is_public = TRUE
				  AND p.deleted_at IS NULL
				  AND NOT EXISTS (
				      SELECT 1 FROM user_blocks ub
				      WHERE (ub.blocker_id = $1 AND ub.blocked_id = p.user_id)
				         OR (ub.blocker_id = p.user_id AND ub.blocked_id = $1)
				  )
			)
			SELECT r.id, r.user_id, r.username, r.type, r.prompt_id, r.prompt_text,
			       r.answer, r.is_public, r.likes_count, r.liked_by_me, r.created_at
			FROM ranked r
			WHERE (
			    $2::uuid IS NULL
			    OR (r.feed_score, r.created_at, r.id) < (
			        SELECT c.feed_score, c.created_at, c.id
			        FROM ranked c
			        WHERE c.id = $2
			    )
			)
			ORDER BY r.feed_score DESC, r.created_at DESC, r.id DESC
			LIMIT $3
		`
		rows, err = r.pool.Query(ctx, authQuery, *viewerID, cursor, fetchLimit)
	}

	if err != nil {
		return nil, fmt.Errorf("query feed: %w", err)
	}
	defer rows.Close()

	return scanPaginatedPosts(rows, limit)
}

func (r *PostRepository) GetUserPublicPosts(ctx context.Context, targetUserID uuid.UUID, viewerID *uuid.UUID, cursor *uuid.UUID, limit int) (*model.PaginatedPostsResponse, error) {
	fetchLimit := limit + 1

	const query = `
		SELECT p.id, p.user_id, u.username, p.type, p.prompt_id, pr.text,
		       p.answer, p.is_public, p.likes_count,
		       CASE
		           WHEN $2::uuid IS NULL THEN FALSE
		           ELSE EXISTS (
		               SELECT 1 FROM post_likes pl
		               WHERE pl.post_id = p.id AND pl.user_id = $2
		           )
		       END AS liked_by_me,
		       p.created_at
		FROM posts p
		JOIN users u ON u.id = p.user_id
		LEFT JOIN prompts pr ON pr.id = p.prompt_id
		WHERE p.user_id = $1
		  AND p.is_public = TRUE
		  AND p.deleted_at IS NULL
		  AND (
		      $3::uuid IS NULL
		      OR (p.created_at, p.id) < (
		          SELECT c.created_at, c.id
		          FROM posts c
		          WHERE c.id = $3 AND c.user_id = $1 AND c.is_public = TRUE AND c.deleted_at IS NULL
		      )
		  )
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT $4
	`

	rows, err := r.pool.Query(ctx, query, targetUserID, viewerID, cursor, fetchLimit)
	if err != nil {
		return nil, fmt.Errorf("query user public posts: %w", err)
	}
	defer rows.Close()

	return scanPaginatedPosts(rows, limit)
}

// GetUserDailyCounts aggregates all posts (including private & soft-deleted) per UTC date since the given timestamp.
func (r *PostRepository) GetUserDailyCounts(ctx context.Context, userID uuid.UUID, since time.Time) (map[string]model.DailyStat, error) {
	const query = `
		SELECT TO_CHAR((created_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day,
		       COUNT(*) FILTER (WHERE type = 'POOP')::int AS poop,
		       COUNT(*) FILTER (WHERE type = 'SEX')::int AS sex
		FROM posts
		WHERE user_id = $1
		  AND created_at >= $2
		GROUP BY day
		ORDER BY day ASC
	`

	rows, err := r.pool.Query(ctx, query, userID, since.UTC())
	if err != nil {
		return nil, fmt.Errorf("query user daily counts: %w", err)
	}
	defer rows.Close()

	result := make(map[string]model.DailyStat, 7)
	for rows.Next() {
		var stat model.DailyStat
		if err := rows.Scan(&stat.Date, &stat.Poop, &stat.Sex); err != nil {
			return nil, fmt.Errorf("scan daily stat: %w", err)
		}
		result[stat.Date] = stat
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate daily stats: %w", err)
	}
	return result, nil
}

func scanPaginatedPosts(rows pgx.Rows, limit int) (*model.PaginatedPostsResponse, error) {
	posts := make([]model.Post, 0, limit)
	for rows.Next() {
		var p model.Post
		var username string
		if err := rows.Scan(
			&p.ID, &p.UserID, &username, &p.Type, &p.PromptID, &p.PromptText,
			&p.Answer, &p.IsPublic, &p.LikesCount, &p.LikedByMe, &p.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan post row: %w", err)
		}
		p.Author = &model.PostAuthor{
			ID:       p.UserID,
			Username: username,
		}
		p.CreatedAt = p.CreatedAt.UTC()
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate post rows: %w", err)
	}

	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}

	var nextCursor *string
	if hasMore && len(posts) > 0 {
		idStr := posts[len(posts)-1].ID.String()
		nextCursor = &idStr
	}

	return &model.PaginatedPostsResponse{
		Data:       posts,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}
