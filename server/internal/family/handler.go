package family

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	appmw "github.com/kai-zer-ru/buhgalter/internal/middleware"
	"github.com/kai-zer-ru/buhgalter/internal/realtime"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
)

type Handler struct {
	Store   *db.Handle
	Audit   *audit.Logger
	Cache   *api_cache.Cache
	Limiter *appmw.IPRateLimiter
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	resp, err := GetMe(r.Context(), h.Store.DB(), info.User.ID)
	if writeErr(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !app_error.DecodeJSONOptional(w, r, &req) {
		return
	}
	resp, err := Create(r.Context(), h.Store.DB(), info.User, req.Name, req.Kind)
	if writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.create", map[string]any{"family_id": resp.Family.ID})
	h.invalidate(r.Context(), []string{info.User.ID})
	app_error.WriteJSON(w, http.StatusCreated, resp)
}

func (h *Handler) Rename(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	resp, err := Rename(r.Context(), h.Store.DB(), info.Scope, req.Name)
	if writeErr(w, r, err) {
		return
	}
	ids, _ := MemberIDs(r.Context(), h.Store.DB(), info.Scope.FamilyID)
	h.audit(r, info, "family.rename", map[string]any{"family_id": info.Scope.FamilyID, "name": req.Name})
	h.invalidate(r.Context(), ids)
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	invites, err := ListInvites(r.Context(), h.Store.DB(), info.Scope, h.baseURL(r))
	if writeErr(w, r, err) {
		return
	}
	if invites == nil {
		invites = []Invite{}
	}
	app_error.WriteJSON(w, http.StatusOK, invites)
}

func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	invite, err := CreateInvite(r.Context(), h.Store.DB(), info.Scope, h.baseURL(r))
	if writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.invite.create", map[string]any{"invite_id": invite.ID})
	app_error.WriteJSON(w, http.StatusCreated, invite)
}

func (h *Handler) RevokeInvite(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if err := RevokeInvite(r.Context(), h.Store.DB(), info.Scope, id); writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.invite.revoke", map[string]any{"invite_id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	if !h.allowInviteAttempt(w, r, info.User.ID) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	preview, err := PreviewInvite(r.Context(), h.Store.DB(), info.User.ID, req.Code)
	if writeErr(w, r, err) {
		return
	}
	app_error.WriteJSON(w, http.StatusOK, preview)
}

func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	if !h.allowInviteAttempt(w, r, info.User.ID) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	hhID, _ := InviteFamilyID(r.Context(), h.Store.DB(), req.Code)
	before, _ := MemberIDs(r.Context(), h.Store.DB(), hhID)
	resp, err := AcceptInvite(r.Context(), h.Store.DB(), info.User.ID, req.Code)
	if writeErr(w, r, err) {
		return
	}
	ids := append(before, info.User.ID)
	h.audit(r, info, "family.invite.accept", map[string]any{"family_id": resp.Family.ID})
	h.invalidate(r.Context(), ids)
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) Leave(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	ids, _ := MemberIDs(r.Context(), h.Store.DB(), info.Scope.FamilyID)
	if err := Leave(r.Context(), h.Store.DB(), info.Scope); writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.leave", map[string]any{"family_id": info.Scope.FamilyID})
	h.invalidate(r.Context(), ids)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Kick(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	target := chi.URLParam(r, "user_id")
	ids, _ := MemberIDs(r.Context(), h.Store.DB(), info.Scope.FamilyID)
	if err := Kick(r.Context(), h.Store.DB(), info.Scope, target); writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.kick", map[string]any{"family_id": info.Scope.FamilyID, "user_id": target})
	h.invalidate(r.Context(), ids)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Transfer(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req struct {
		UserID string `json:"user_id"`
	}
	if !app_error.DecodeJSON(w, r, &req) {
		return
	}
	resp, err := Transfer(r.Context(), h.Store.DB(), info.Scope, strings.TrimSpace(req.UserID))
	if writeErr(w, r, err) {
		return
	}
	ids, _ := MemberIDs(r.Context(), h.Store.DB(), info.Scope.FamilyID)
	h.audit(r, info, "family.transfer", map[string]any{"family_id": info.Scope.FamilyID, "user_id": req.UserID})
	h.invalidate(r.Context(), ids)
	app_error.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) Dissolve(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	var req struct {
		ConfirmMembers bool `json:"confirm_members"`
	}
	if !app_error.DecodeJSONOptional(w, r, &req) {
		return
	}
	ids, _ := MemberIDs(r.Context(), h.Store.DB(), info.Scope.FamilyID)
	res, err := DissolveWithData(r.Context(), h.Store.DB(), info.Scope, req.ConfirmMembers)
	if writeErr(w, r, err) {
		return
	}
	h.audit(r, info, "family.dissolve", map[string]any{
		"family_id":  info.Scope.FamilyID,
		"wallet_ids": res.WalletIDs,
		"moved":      res.Moved,
	})
	h.invalidate(r.Context(), ids)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) allowInviteAttempt(w http.ResponseWriter, r *http.Request, userID string) bool {
	if h.Limiter == nil || h.Limiter.Allow(userID) {
		return true
	}
	app_error.WriteR(w, r, http.StatusTooManyRequests, app_error.RateLimited)
	return false
}

func (h *Handler) baseURL(r *http.Request) string {
	if ext, err := settings_cache.ExternalURL(r.Context(), h.Store.DB()); err == nil && ext.Valid {
		if u := strings.TrimRight(strings.TrimSpace(ext.String), "/"); u != "" {
			return u
		}
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (h *Handler) audit(r *http.Request, info auth.AuthInfo, action string, details map[string]any) {
	if h.Audit == nil {
		return
	}
	_ = h.Audit.Log(action, info.User.ID, info.User.Login, auth.ClientIP(r), details)
}

func (h *Handler) invalidate(_ context.Context, userIDs []string) {
	seen := make(map[string]struct{}, len(userIDs))
	for _, id := range userIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if h.Cache != nil {
			h.Cache.InvalidateUser(id)
		} else {
			realtime.NotifyUserDataChanged(id)
		}
	}
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrAlreadyMember):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_ALREADY_MEMBER")
	case errors.Is(err, ErrNotMember):
		app_error.WriteR(w, r, http.StatusNotFound, "ERR_FAMILY_NOT_MEMBER")
	case errors.Is(err, ErrOwnerOnly):
		app_error.WriteR(w, r, http.StatusForbidden, "ERR_FAMILY_OWNER_ONLY")
	case errors.Is(err, ErrOwnerCannotLeave):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_OWNER_CANNOT_LEAVE")
	case errors.Is(err, ErrHasMembers):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_HAS_MEMBERS")
	case errors.Is(err, ErrHasSharedData):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_HAS_SHARED_DATA")
	case errors.Is(err, ErrNoOriginalOwner):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_UNSHARE_NO_ORIGINAL_OWNER")
	case errors.Is(err, ErrOwnerDeleteBlocked):
		app_error.WriteR(w, r, http.StatusConflict, "ERR_FAMILY_OWNER_DELETE")
	case errors.Is(err, ErrInviteInvalid):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_INVITE_INVALID")
	case errors.Is(err, ErrMemberNotFound):
		app_error.WriteR(w, r, http.StatusNotFound, "ERR_FAMILY_MEMBER_NOT_FOUND")
	case errors.Is(err, ErrCannotKickSelf):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FAMILY_CANNOT_KICK_SELF")
	case errors.Is(err, ErrNameRequired), errors.Is(err, ErrNameTooLong):
		app_error.WriteR(w, r, http.StatusBadRequest, app_error.ValidationError, "ERR_FAMILY_NAME")
	case errors.Is(err, ErrInvalidKind):
		app_error.WriteR(w, r, http.StatusBadRequest, "ERR_FAMILY_KIND")
	default:
		app_error.WriteInternal(w, r, err)
	}
	return true
}
