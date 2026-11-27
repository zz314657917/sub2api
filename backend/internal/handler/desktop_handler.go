package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type DesktopModelKeyProvider interface {
	EnsureDesktopModelKey(context.Context, int64) (*service.APIKey, error)
}

type DesktopHandler struct {
	sessions    *service.DesktopSessions
	concurrency service.ConcurrencyCache
	usage       *service.UsageService
	modelKeys   DesktopModelKeyProvider
}

func NewDesktopHandler(s *service.DesktopSessions, concurrency service.ConcurrencyCache, usage *service.UsageService, modelKeys DesktopModelKeyProvider) *DesktopHandler {
	return &DesktopHandler{sessions: s, concurrency: concurrency, usage: usage, modelKeys: modelKeys}
}

// Browser approval is a same-origin JSON POST authenticated by the existing
// website JWT middleware (including session binding); never send that JWT to loopback.
func (h *DesktopHandler) Authorize(c *gin.Context) {
	if c.GetHeader("Origin") != "https://ai.3zapi.com" || c.ContentType() != "application/json" {
		response.Forbidden(c, "Approval requires the first-party website")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Website sign-in required")
		return
	}
	var req service.DesktopConsent
	if c.ShouldBindJSON(&req) != nil {
		response.ErrorFrom(c, service.ErrDesktopRequest)
		return
	}
	code, err := h.sessions.Authorize(c.Request.Context(), subject.UserID, req)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"code": code, "state": req.State, "expires_in": 120})
}
func (h *DesktopHandler) Token(c *gin.Context) {
	var req struct {
		GrantType string `json:"grant_type"`
		Client    string `json:"client_id"`
		Code      string `json:"code"`
		Redirect  string `json:"redirect_uri"`
		Verifier  string `json:"code_verifier"`
		Refresh   string `json:"refresh_token"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Client != service.DesktopClient {
		response.ErrorFrom(c, service.ErrDesktopRequest)
		return
	}
	var pair *service.DesktopPair
	var err error
	switch req.GrantType {
	case "authorization_code":
		pair, err = h.sessions.Exchange(c.Request.Context(), req.Code, req.Redirect, req.Verifier)
	case "refresh_token":
		pair, err = h.sessions.Refresh(c.Request.Context(), req.Refresh)
	default:
		response.ErrorWithDetails(c, 400, "Unsupported grant type", "unsupported_grant_type", nil)
		return
	}
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, pair)
}
func (h *DesktopHandler) Revoke(c *gin.Context) {
	var req struct {
		Client string `json:"client_id"`
		Token  string `json:"token"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Client != service.DesktopClient || req.Token == "" {
		response.ErrorFrom(c, service.ErrDesktopRequest)
		return
	}
	if response.ErrorFrom(c, h.sessions.Revoke(c.Request.Context(), req.Token)) {
		return
	}
	response.Success(c, gin.H{"revoked": true})
}

// Attach only to explicitly registered desktop resource routes.
func (h *DesktopHandler) RequireAccess(c *gin.Context) {
	scheme, token, ok := strings.Cut(c.GetHeader("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		response.ErrorFrom(c, service.ErrDesktopAccess)
		c.Abort()
		return
	}
	user, perms, err := h.sessions.AccessWithPermissions(c.Request.Context(), token)
	if response.ErrorFrom(c, err) {
		c.Abort()
		return
	}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: user.ID})
	c.Set(string(middleware.ContextKeyUserRole), user.Role)
	if perms.ModelKey {
		c.Set("desktop_model_key_user_id", user.ID)
	}
	if perms.Summary {
		c.Set("desktop_summary_user", user)
	}
	c.Set("desktop_profile", gin.H{"id": user.ID, "email": user.Email, "username": user.Username})
	c.Next()
}
func (h *DesktopHandler) Me(c *gin.Context) {
	response.Success(c, gin.H{"user": c.MustGet("desktop_profile")})
}
func (h *DesktopHandler) Summary(c *gin.Context) {
	value, _ := c.Get("desktop_summary_user")
	u, ok := value.(*service.User)
	if !ok || u == nil {
		response.ErrorWithDetails(c, http.StatusForbidden, "Account summary consent required", "insufficient_scope", nil)
		return
	}
	if c.Request.URL.RawQuery != "" {
		response.ErrorFrom(c, service.ErrDesktopRequest)
		return
	}
	data := gin.H{"user_id": u.ID, "points": u.Balance, "concurrency_current": nil, "concurrency_limit": u.Concurrency, "today_tokens": nil, "today_requests": nil}
	ctx := c.Request.Context()
	if h.concurrency != nil {
		if current, err := h.concurrency.GetUserConcurrency(ctx, u.ID); err == nil {
			data["concurrency_current"] = current
		}
	}
	if h.usage != nil {
		start := timezone.Today()
		if stats, err := h.usage.GetStatsByUser(ctx, u.ID, start, start.AddDate(0, 0, 1)); err == nil && stats != nil {
			data["today_tokens"], data["today_requests"] = stats.TotalTokens, stats.TotalRequests
		}
	}
	response.Success(c, data)
}

// ModelKey never accepts a target account, key, or routing parameters.
func (h *DesktopHandler) ModelKey(c *gin.Context) {
	userID := c.GetInt64("desktop_model_key_user_id")
	if userID <= 0 {
		response.ErrorWithDetails(c, http.StatusForbidden, "Model key consent required", "insufficient_scope", nil)
		return
	}
	var firstByte [1]byte
	if _, err := io.ReadFull(c.Request.Body, firstByte[:]); err != io.EOF || c.Request.URL.RawQuery != "" {
		response.ErrorFrom(c, service.ErrDesktopRequest)
		return
	}
	key, err := h.modelKeys.EnsureDesktopModelKey(c.Request.Context(), userID)
	if err != nil {
		// Expose only known, actionable errors. Never log a repository error that
		// could contain a database value, or forward its metadata to the client.
		for _, safeErr := range []error{service.ErrDesktopModelKeyUnavailable, service.ErrDesktopModelKeyTemplate, service.ErrUserNotFound, service.ErrUserNotActive} {
			if errors.Is(err, safeErr) {
				response.ErrorFrom(c, safeErr)
				return
			}
		}
	}
	if err != nil || key == nil || key.UserID != userID || key.Key == "" {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return
	}
	response.Success(c, gin.H{"key": key.Key})
}

func DesktopHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	c.Next()
}
