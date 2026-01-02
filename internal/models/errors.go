package models

import "errors"

//--------------------------------------------------------------------------------------|

var (
	ErrSessionNotFound       = errors.New("session not found")
	ErrPostNotFound          = errors.New("post not found")
	ErrCommentNotFound       = errors.New("comment not found")
	ErrParentCommentNotFound = errors.New("parent comment not found")
	ErrUniqueConstraint      = errors.New("unique constraint violation")
	ErrForeignKeyConstraint  = errors.New("foreign key constraint violation")
)
