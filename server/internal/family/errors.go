package family

import "errors"

var (
	ErrAlreadyMember      = errors.New("already a family member")
	ErrNotMember          = errors.New("not a family member")
	ErrOwnerOnly          = errors.New("family owner only")
	ErrOwnerCannotLeave   = errors.New("owner cannot leave")
	ErrHasMembers         = errors.New("family has members")
	ErrHasSharedData      = errors.New("family has shared data")
	ErrNoOriginalOwner    = errors.New("unshare no original owner")
	ErrOwnerDeleteBlocked = errors.New("cannot delete family owner")
	ErrInviteInvalid      = errors.New("invite invalid")
	ErrMemberNotFound     = errors.New("family member not found")
	ErrCannotKickSelf     = errors.New("cannot kick self")
	ErrNameRequired       = errors.New("family name required")
	ErrNameTooLong        = errors.New("family name too long")
	ErrInvalidKind        = errors.New("family kind invalid")
)
