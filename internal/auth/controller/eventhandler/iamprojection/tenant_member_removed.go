package iamprojection

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/pkg/messaging"
)

type TenantMemberRemovedHandler struct {
	repo outputport.IAMProjectionRepository
}

var _ messaging.TypedHandler = (*TenantMemberRemovedHandler)(nil)

func NewTenantMemberRemovedHandler(repo outputport.IAMProjectionRepository) *TenantMemberRemovedHandler {
	return &TenantMemberRemovedHandler{repo: repo}
}

func (h *TenantMemberRemovedHandler) MessageType() string {
	return "tenant.member.removed"
}

func (h *TenantMemberRemovedHandler) Handle(ctx context.Context, msg messaging.Envelope) error {
	var payload struct {
		TenantID string `json:"tenant_id"`
		UserID   uint   `json:"user_id"`
	}
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		return messaging.DeadLetterError(
			fmt.Errorf("decode tenant.member.removed payload: %w", err),
			"invalid tenant.member.removed payload",
		)
	}
	if err := h.repo.DeleteTenantMembership(ctx, payload.TenantID, payload.UserID); err != nil {
		return messaging.RetryableError(
			fmt.Errorf("project tenant.member.removed: %w", err),
			"projection store unavailable",
		)
	}
	return nil
}
