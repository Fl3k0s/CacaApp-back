package service

import (
	"context"
	"errors"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/repository"
	"github.com/google/uuid"
)

type FriendService struct {
	friendRepo *repository.FriendRepository
	userRepo   *repository.UserRepository
	modRepo    *repository.ModerationRepository
}

func NewFriendService(
	friendRepo *repository.FriendRepository,
	userRepo *repository.UserRepository,
	modRepo *repository.ModerationRepository,
) *FriendService {
	return &FriendService{
		friendRepo: friendRepo,
		userRepo:   userRepo,
		modRepo:    modRepo,
	}
}

func (s *FriendService) ListFriends(ctx context.Context, userID uuid.UUID) ([]model.FriendSummary, error) {
	friends, err := s.friendRepo.ListAcceptedFriends(ctx, userID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	return friends, nil
}

func (s *FriendService) ListPendingRequests(ctx context.Context, userID uuid.UUID) ([]model.FriendRequestItem, error) {
	reqs, err := s.friendRepo.ListPendingReceivedRequests(ctx, userID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	return reqs, nil
}

func (s *FriendService) SendRequest(ctx context.Context, requesterID, targetUserID uuid.UUID) (*model.Friendship, error) {
	if targetUserID == uuid.Nil {
		return nil, model.NewValidationError("target_user_id is required", map[string]string{
			"target_user_id": "must be a valid UUID",
		})
	}
	if requesterID == targetUserID {
		return nil, model.NewBadRequestError("SELF_FRIENDSHIP", "You cannot send a friend request to yourself")
	}

	exists, err := s.userRepo.Exists(ctx, targetUserID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	if !exists {
		return nil, model.NewNotFoundError("USER_NOT_FOUND", "Target user not found")
	}

	blocked, err := s.modRepo.IsBlockedEitherWay(ctx, requesterID, targetUserID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	if blocked {
		return nil, model.NewForbiddenError("USER_BLOCKED", "Cannot send a friend request to this user")
	}

	friendship, err := s.friendRepo.CreateOrReopenRequest(ctx, requesterID, targetUserID)
	if err != nil {
		var appErr *model.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, model.NewInternalError(err)
	}

	return friendship, nil
}

func (s *FriendService) RespondRequest(ctx context.Context, requestID, addresseeID uuid.UUID, action model.FriendRequestAction) (*model.Friendship, error) {
	if !action.Valid() {
		return nil, model.NewValidationError("Invalid action", map[string]string{
			"action": "must be ACCEPT or REJECT",
		})
	}

	newStatus := model.FriendshipRejected
	if action == model.FriendActionAccept {
		newStatus = model.FriendshipAccepted
	}

	updated, err := s.friendRepo.RespondToRequest(ctx, requestID, addresseeID, newStatus)
	if err != nil {
		var appErr *model.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("REQUEST_NOT_FOUND", "Friend request not found")
		}
		return nil, model.NewInternalError(err)
	}

	return updated, nil
}

func (s *FriendService) RemoveFriend(ctx context.Context, userID, friendID uuid.UUID) error {
	if userID == friendID {
		return model.NewBadRequestError("INVALID_TARGET", "Cannot unfriend yourself")
	}

	deleted, err := s.friendRepo.DeleteFriendship(ctx, userID, friendID)
	if err != nil {
		return model.NewInternalError(err)
	}
	if !deleted {
		return model.NewNotFoundError("FRIENDSHIP_NOT_FOUND", "Friendship not found")
	}
	return nil
}
