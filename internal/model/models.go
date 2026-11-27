package model

import (
	"time"

	"github.com/google/uuid"
)

type ActivityType string

const (
	ActivityPoop ActivityType = "POOP"
	ActivitySex  ActivityType = "SEX"
)

func (a ActivityType) Valid() bool {
	return a == ActivityPoop || a == ActivitySex
}

type FriendshipStatus string

const (
	FriendshipPending  FriendshipStatus = "PENDING"
	FriendshipAccepted FriendshipStatus = "ACCEPTED"
	FriendshipRejected FriendshipStatus = "REJECTED"
)

type ProfileFriendshipStatus string

const (
	ProfileFriendshipNone            ProfileFriendshipStatus = "NONE"
	ProfileFriendshipPendingSent     ProfileFriendshipStatus = "PENDING_SENT"
	ProfileFriendshipPendingReceived ProfileFriendshipStatus = "PENDING_RECEIVED"
	ProfileFriendshipFriends         ProfileFriendshipStatus = "FRIENDS"
)

type FriendRequestAction string

const (
	FriendActionAccept FriendRequestAction = "ACCEPT"
	FriendActionReject FriendRequestAction = "REJECT"
)

func (a FriendRequestAction) Valid() bool {
	return a == FriendActionAccept || a == FriendActionReject
}

type ReportReason string

const (
	ReportReasonSpam     ReportReason = "SPAM"
	ReportReasonHate     ReportReason = "HATE"
	ReportReasonExplicit ReportReason = "EXPLICIT"
	ReportReasonOther    ReportReason = "OTHER"
)

func (r ReportReason) Valid() bool {
	switch r {
	case ReportReasonSpam, ReportReasonHate, ReportReasonExplicit, ReportReasonOther:
		return true
	default:
		return false
	}
}

// --- Domain Entities ---

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	PoopCount    int       `json:"poop_count"`
	SexCount     int       `json:"sex_count"`
	CreatedAt    time.Time `json:"created_at"`
}

type RefreshToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type Prompt struct {
	ID       int          `json:"id"`
	Type     ActivityType `json:"type"`
	Text     string       `json:"text"`
	IsActive bool         `json:"-"`
}

type PostAuthor struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

type Post struct {
	ID         uuid.UUID    `json:"id"`
	UserID     uuid.UUID    `json:"user_id"`
	Author     *PostAuthor  `json:"author,omitempty"`
	Type       ActivityType `json:"type"`
	PromptID   *int         `json:"prompt_id,omitempty"`
	PromptText *string      `json:"prompt_text,omitempty"`
	Answer     *string      `json:"answer,omitempty"`
	IsPublic   bool         `json:"is_public"`
	LikesCount int          `json:"likes_count"`
	LikedByMe  bool         `json:"liked_by_me"`
	CreatedAt  time.Time    `json:"created_at"`
	DeletedAt  *time.Time   `json:"-"`
}

type Friendship struct {
	ID          uuid.UUID        `json:"id"`
	RequesterID uuid.UUID        `json:"requester_id"`
	AddresseeID uuid.UUID        `json:"addressee_id"`
	Status      FriendshipStatus `json:"status"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type PostReport struct {
	ID         uuid.UUID    `json:"id"`
	PostID     uuid.UUID    `json:"post_id"`
	ReporterID uuid.UUID    `json:"reporter_id"`
	Reason     ReportReason `json:"reason"`
	CreatedAt  time.Time    `json:"created_at"`
}

// --- Request DTOs ---

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Username string `json:"username"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token,omitempty"`
}

type CreatePostRequest struct {
	Type     ActivityType `json:"type"`
	PromptID *int         `json:"prompt_id,omitempty"`
	Answer   *string      `json:"answer,omitempty"`
	IsPublic bool         `json:"is_public"`
}

type CreateFriendRequestInput struct {
	TargetUserID uuid.UUID `json:"target_user_id"`
}

type RespondFriendRequestInput struct {
	Action FriendRequestAction `json:"action"`
}

type ReportPostRequest struct {
	Reason ReportReason `json:"reason"`
}

// --- Response DTOs ---

type AuthResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	User         User   `json:"user"`
}

type RefreshResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

type CreatePostResponse struct {
	Post      Post `json:"post"`
	PoopCount int  `json:"poop_count"`
	SexCount  int  `json:"sex_count"`
}

type LikeResponse struct {
	LikesCount int  `json:"likes_count"`
	LikedByMe  bool `json:"liked_by_me"`
}

type PaginatedPostsResponse struct {
	Data       []Post  `json:"data"`
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

type UserProfileResponse struct {
	ID               uuid.UUID               `json:"id"`
	Username         string                  `json:"username"`
	PoopCount        int                     `json:"poop_count"`
	SexCount         int                     `json:"sex_count"`
	FriendshipStatus ProfileFriendshipStatus `json:"friendship_status"`
}

type StatsTotals struct {
	Poop int `json:"poop"`
	Sex  int `json:"sex"`
}

type StatsRatio struct {
	PoopPct float64 `json:"poop_pct"`
	SexPct  float64 `json:"sex_pct"`
}

type DailyStat struct {
	Date string `json:"date"`
	Poop int    `json:"poop"`
	Sex  int    `json:"sex"`
}

type UserStatsResponse struct {
	Totals    StatsTotals `json:"totals"`
	Ratio     StatsRatio  `json:"ratio"`
	Last7Days []DailyStat `json:"last_7_days"`
}

type FriendSummary struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	PoopCount    int       `json:"poop_count"`
	SexCount     int       `json:"sex_count"`
	FriendsSince time.Time `json:"friends_since"`
}

type FriendRequestItem struct {
	ID        uuid.UUID        `json:"id"`
	Requester UserProfileBrief `json:"requester"`
	Status    FriendshipStatus `json:"status"`
	CreatedAt time.Time        `json:"created_at"`
}

type UserProfileBrief struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	PoopCount int       `json:"poop_count"`
	SexCount  int       `json:"sex_count"`
}

type MessageResponse struct {
	Message string `json:"message"`
}
