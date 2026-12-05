package models

import "errors"

var (
	ErrNotificationNotFound = errors.New("notification not found")
	ErrNoteInviteNotFound   = errors.New("note invite not found")
	ErrNoteInviteGone       = errors.New("note invite expired or revoked")
	ErrValidation           = errors.New("validation failed")
	ErrUserExists           = errors.New("user already exists")
	ErrUserNotFound         = errors.New("user not found")
	ErrInvalidCredentials   = errors.New("invalid login or password")
	ErrInvalidToken         = errors.New("invalid token")
	ErrNoteNotFound         = errors.New("note not found")
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
	ErrWrongPassword        = errors.New("wrong password")
	ErrBlockNotFound        = errors.New("block not found")
	ErrAttachmentNotFound   = errors.New("attachment not found")
	ErrUnsupportedFileType  = errors.New("unsupported file type")
	ErrTagNotFound          = errors.New("tag not found")
	ErrTagExists            = errors.New("tag already exists")
	ErrOAuthAccount         = errors.New("account registered via oauth")
	ErrInvalidCode          = errors.New("invalid 2fa code")
	ErrTwoFactorEnabled     = errors.New("2fa already enabled")
	ErrForbidden            = errors.New("forbidden")
	ErrNoteConflict         = errors.New("note was changed by someone else")
	ErrAPITokenNotFound     = errors.New("api token not found")
	ErrAPITokenLimit        = errors.New("too many api tokens")
)
