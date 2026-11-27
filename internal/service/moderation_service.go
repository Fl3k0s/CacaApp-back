package service

import (
	"context"
	"errors"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/repository"
	"github.com/google/uuid"
)

type ModerationService struct {
	modRepo  *repository.ModerationRepository
	postRepo *repository.PostRepository
	userRepo *repository.UserRepository
}

func NewModerationService(
	modRepo *repository.ModerationRepository,
	postRepo *repository.PostRepository,
	userRepo *repository.UserRepository,
) *ModerationService {
	return &ModerationService{
		modRepo:  modRepo,
		postRepo: postRepo,
		userRepo: userRepo,
	}
}

func (s *ModerationService) ReportPost(ctx context.Context, postID, reporterID uuid.UUID, reason model.ReportReason) (*model.PostReport, error) {
	if !reason.Valid() {
		return nil, model.NewValidationError("Invalid report reason", map[string]string{
			"reason": "must be SPAM, HATE, EXPLICIT, or OTHER",
		})
	}

	post, err := s.postRepo.GetByID(ctx, postID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("POST_NOT_FOUND", "Post not found")
		}
		return nil, model.NewInternalError(err)
	}
	if post.DeletedAt != nil || !post.IsPublic {
		return nil, model.NewNotFoundError("POST_NOT_FOUND", "Post not found")
	}
	if post.UserID == reporterID {
		return nil, model.NewBadRequestError("SELF_REPORT", "You cannot report your own post")
	}

	report, err := s.modRepo.CreatePostReport(ctx, postID, reporterID, reason)
	if err != nil {
		if errors.Is(err, model.ErrAlreadyReported) {
			return nil, model.NewConflictError("ALREADY_REPORTED", "You have already reported this post")
		}
		return nil, model.NewInternalError(err)
	}
	return report, nil
}

func (s *ModerationService) BlockUser(ctx context.Context, blockerID, blockedID uuid.UUID) error {
	if blockerID == blockedID {
		return model.NewBadRequestError("SELF_BLOCK", "You cannot block yourself")
	}

	exists, err := s.userRepo.Exists(ctx, blockedID)
	if err != nil {
		return model.NewInternalError(err)
	}
	if !exists {
		return model.NewNotFoundError("USER_NOT_FOUND", "User not found")
	}

	if err := s.modRepo.BlockUserAtomic(ctx, blockerID, blockedID); err != nil {
		return model.NewInternalError(err)
	}
	return nil
}
