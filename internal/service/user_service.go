package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/repository"
	"github.com/google/uuid"
)

type UserService struct {
	userRepo   *repository.UserRepository
	postRepo   *repository.PostRepository
	friendRepo *repository.FriendRepository
	modRepo    *repository.ModerationRepository
}

func NewUserService(
	userRepo *repository.UserRepository,
	postRepo *repository.PostRepository,
	friendRepo *repository.FriendRepository,
	modRepo *repository.ModerationRepository,
) *UserService {
	return &UserService{
		userRepo:   userRepo,
		postRepo:   postRepo,
		friendRepo: friendRepo,
		modRepo:    modRepo,
	}
}

func (s *UserService) GetMe(ctx context.Context, userID uuid.UUID) (*model.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
		return nil, model.NewInternalError(err)
	}
	return user, nil
}

func (s *UserService) GetProfile(ctx context.Context, targetID uuid.UUID, viewerID *uuid.UUID) (*model.UserProfileResponse, error) {
	if viewerID != nil && *viewerID != targetID {
		blocked, err := s.modRepo.IsBlockedEitherWay(ctx, *viewerID, targetID)
		if err != nil {
			return nil, model.NewInternalError(err)
		}
		if blocked {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
	}

	user, err := s.userRepo.GetByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
		return nil, model.NewInternalError(err)
	}

	status := model.ProfileFriendshipNone
	if viewerID != nil {
		status, err = s.friendRepo.GetProfileStatus(ctx, *viewerID, targetID)
		if err != nil {
			return nil, model.NewInternalError(err)
		}
	}

	return &model.UserProfileResponse{
		ID:               user.ID,
		Username:         user.Username,
		PoopCount:        user.PoopCount,
		SexCount:         user.SexCount,
		FriendshipStatus: status,
	}, nil
}

func (s *UserService) GetStats(ctx context.Context, targetID uuid.UUID, viewerID *uuid.UUID) (*model.UserStatsResponse, error) {
	if viewerID != nil && *viewerID != targetID {
		blocked, err := s.modRepo.IsBlockedEitherWay(ctx, *viewerID, targetID)
		if err != nil {
			return nil, model.NewInternalError(err)
		}
		if blocked {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
	}

	user, err := s.userRepo.GetByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
		return nil, model.NewInternalError(err)
	}

	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	windowStart := todayStart.AddDate(0, 0, -6)

	dailyMap, err := s.postRepo.GetUserDailyCounts(ctx, targetID, windowStart)
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	last7 := make([]model.DailyStat, 0, 7)
	for i := 0; i < 7; i++ {
		dayKey := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		if stat, ok := dailyMap[dayKey]; ok {
			last7 = append(last7, stat)
		} else {
			last7 = append(last7, model.DailyStat{
				Date: dayKey,
				Poop: 0,
				Sex:  0,
			})
		}
	}

	poopPct, sexPct := ComputeRatio(user.PoopCount, user.SexCount)

	return &model.UserStatsResponse{
		Totals: model.StatsTotals{
			Poop: user.PoopCount,
			Sex:  user.SexCount,
		},
		Ratio: model.StatsRatio{
			PoopPct: poopPct,
			SexPct:  sexPct,
		},
		Last7Days: last7,
	}, nil
}

func (s *UserService) GetUserPosts(ctx context.Context, targetID uuid.UUID, viewerID *uuid.UUID, cursor *uuid.UUID, limit int) (*model.PaginatedPostsResponse, error) {
	if viewerID != nil && *viewerID != targetID {
		blocked, err := s.modRepo.IsBlockedEitherWay(ctx, *viewerID, targetID)
		if err != nil {
			return nil, model.NewInternalError(err)
		}
		if blocked {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
	}

	exists, err := s.userRepo.Exists(ctx, targetID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	if !exists {
		return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
	}

	limit = clampLimit(limit)
	resp, err := s.postRepo.GetUserPublicPosts(ctx, targetID, viewerID, cursor, limit)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	return resp, nil
}

func (s *UserService) SearchByUsername(ctx context.Context, viewerID uuid.UUID, rawUsername string) (*model.UserProfileResponse, error) {
	username := strings.TrimSpace(rawUsername)
	if username == "" {
		return nil, model.NewValidationError("username query parameter is required", map[string]string{
			"username": "is required",
		})
	}

	user, err := s.userRepo.FindByExactUsername(ctx, username)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "No user found with that username")
		}
		return nil, model.NewInternalError(err)
	}

	if user.ID != viewerID {
		blocked, err := s.modRepo.IsBlockedEitherWay(ctx, viewerID, user.ID)
		if err != nil {
			return nil, model.NewInternalError(err)
		}
		if blocked {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "No user found with that username")
		}
	}

	status, err := s.friendRepo.GetProfileStatus(ctx, viewerID, user.ID)
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	return &model.UserProfileResponse{
		ID:               user.ID,
		Username:         user.Username,
		PoopCount:        user.PoopCount,
		SexCount:         user.SexCount,
		FriendshipStatus: status,
	}, nil
}

// ComputeRatio returns rounded percentages (2 decimal places) summing to 100 when total > 0.
func ComputeRatio(poop, sex int) (poopPct float64, sexPct float64) {
	total := poop + sex
	if total <= 0 {
		return 0, 0
	}
	poopPct = math.Round((float64(poop)/float64(total))*10000) / 100
	sexPct = math.Round((100.0-poopPct)*100) / 100
	return poopPct, sexPct
}
