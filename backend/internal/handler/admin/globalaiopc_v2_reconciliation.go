package admin

import (
	"errors"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type GlobalAIOPCV2ReconciliationHandler struct{ ledger service.GlobalAIOPCV2Ledger }

func NewGlobalAIOPCV2ReconciliationHandler(ledger service.GlobalAIOPCV2Ledger) *GlobalAIOPCV2ReconciliationHandler {
	return &GlobalAIOPCV2ReconciliationHandler{ledger}
}
func (h *GlobalAIOPCV2ReconciliationHandler) List(c *gin.Context) {
	after, err := strconv.ParseInt(c.DefaultQuery("after_id", "0"), 10, 64)
	limit, e := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || e != nil || after < 0 || limit < 1 || limit > 100 {
		response.BadRequest(c, "Invalid review page")
		return
	}
	ts, next, err := h.ledger.ListReview(c.Request.Context(), after, limit)
	if err != nil {
		response.InternalError(c, "Could not load V2 video reconciliation tasks")
		return
	}
	response.Success(c, gin.H{"items": ts, "next_after_id": next})
}
func (h *GlobalAIOPCV2ReconciliationHandler) Resolve(c *gin.Context) {
	actor, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || actor.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity is required for reconciliation")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	var in service.GlobalAIOPCV2Resolution
	if err != nil || id < 1 || c.ShouldBindJSON(&in) != nil {
		response.BadRequest(c, "Invalid reconciliation request")
		return
	}
	t, err := h.ledger.Resolve(c.Request.Context(), id, actor.UserID, in)
	switch {
	case errors.Is(err, service.ErrGlobalAIOPCV2Conflict):
		response.Error(c, 409, "Task state or upstream identifier has changed")
	case errors.Is(err, service.ErrGlobalAIOPCV2InvalidEvidence):
		response.BadRequest(c, "A valid bill/refund reference and an amount within the frozen cap are required for the selected action")
	case err != nil:
		response.InternalError(c, "Reconciliation transaction did not complete")
	default:
		response.Success(c, t)
	}
}
