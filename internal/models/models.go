// Package models defines the core domain models and data structures
// used throughout the application including User, Post, Comment,
// Category, Session, and related types.
package models

import (
	"database/sql"
	"time"
)

//--------------------------------------------------------------------------------------|

const (
	MaxCommentDepth = 9

	RoleUser      = "user"
	RoleModerator = "moderator"
	RoleAdmin     = "admin"

	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"

	ReportReasonIrrelevant = "irrelevant"
	ReportReasonObscene    = "obscene"
	ReportReasonIllegal    = "illegal"
	ReportReasonInsulting  = "insulting"

	ReportStatusPending   = "pending"
	ReportStatusResolved  = "resolved"
	ReportStatusDismissed = "dismissed"

	TargetPost    = "post"
	TargetComment = "comment"

	NotificationTypeLike    = "like"
	NotificationTypeDislike = "dislike"
	NotificationTypeComment = "comment"
)

//--------------------------------------------------------------------------------------|

type User struct {
	ID           int            `db:"id" json:"id"`
	Username     string         `db:"username" json:"username"`
	Email        string         `db:"email" json:"email"`
	PasswordHash sql.NullString `db:"password_hash" json:"-"`
	GoogleID     sql.NullString `db:"google_id" json:"google_id"`
	GithubID     sql.NullString `db:"github_id" json:"github_id"`
	CreatedAt    time.Time      `db:"created_at" json:"created_at"`
	Role         string         `db:"role" json:"role"`
}

//--------------------------------------------------------------------------------------|

type Post struct {
	ID             int            `db:"id" json:"id"`
	UserID         int            `db:"user_id" json:"user_id"`
	Username       string         `db:"username" json:"username"`
	Title          string         `db:"title" json:"title"`
	Body           string         `db:"body" json:"body"`
	ImageURL       sql.NullString `db:"image_url" json:"image_url"`
	CreatedAt      time.Time      `db:"created_at" json:"created_at"`
	Likes          int            `db:"likes" json:"likes"`
	Dislikes       int            `db:"dislikes" json:"dislikes"`
	UserLike       sql.NullInt64  `db:"user_like" json:"user_like"`
	ApprovalStatus string         `db:"approval_status" json:"approval_status"`
	Approved       bool           `db:"approved" json:"approved"`
	Categories     []Category     `json:"categories"`
}

//--------------------------------------------------------------------------------------|

type Comment struct {
	ID             int           `db:"id" json:"id"`
	PostID         int           `db:"post_id" json:"post_id"`
	UserID         int           `db:"user_id" json:"user_id"`
	ViewerID       int           `db:"viewer_id" json:"viewer_id"`
	Username       string        `db:"username" json:"username"`
	ParentID       sql.NullInt64 `db:"parent_id" json:"parent_id,omitempty"`
	Body           string        `db:"body" json:"body"`
	CreatedAt      time.Time     `db:"created_at" json:"created_at"`
	Likes          int           `db:"likes" json:"likes"`
	Dislikes       int           `db:"dislikes" json:"dislikes"`
	UserLike       sql.NullInt64 `db:"user_like" json:"user_like"`
	Depth          int           `json:"depth"`
	ApprovalStatus string        `db:"approval_status" json:"approval_status"`
	Approved       bool          `db:"approved" json:"approved"`
	MaxDepth       int           `json:"max_depth"`
	Children       []*Comment    `json:"children"`
}

//--------------------------------------------------------------------------------------|

type Category struct {
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

//--------------------------------------------------------------------------------------|

type Session struct {
	ID        string    `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
}

//--------------------------------------------------------------------------------------|

type ModeratorRequest struct {
	ID          int           `db:"id"`
	UserID      int           `db:"user_id"`
	Username    string        `db:"username"`
	Status      string        `db:"status"`
	RequestedAt time.Time     `db:"requested_at"`
	ReviewedBy  sql.NullInt64 `db:"reviewed_by"`
	ReviewedAt  sql.NullTime  `db:"reviewed_at"`
}

//--------------------------------------------------------------------------------------|

type Report struct {
	ID            int            `db:"id"`
	ReporterID    int            `db:"reporter_id"`
	ReporterName  string         `db:"reporter_name"`
	TargetType    string         `db:"target_type"`
	TargetID      int            `db:"target_id"`
	Reason        string         `db:"reason"`
	Description   string         `db:"description"`
	Status        string         `db:"status"`
	CreatedAt     time.Time      `db:"created_at"`
	ReviewedBy    sql.NullInt64  `db:"reviewed_by"`
	AdminResponse sql.NullString `db:"admin_response"`
	ResolvedAt    sql.NullTime   `db:"resolved_at"`
}

//--------------------------------------------------------------------------------------|

type Notification struct {
	ID               int       `db:"id"`
	UserID           int       `db:"user_id"`
	ActorID          int       `db:"actor_id"`
	ActorUsername    string    `db:"actor_username"`
	TargetType       string    `db:"target_type"`
	TargetID         int       `db:"target_id"`
	TargetTitle      string    `db:"target_title"`
	LinkID           int       `db:"link_id"`
	NotificationType string    `db:"notification_type"`
	IsRead           bool      `db:"is_read"`
	CreatedAt        time.Time `db:"created_at"`
}
