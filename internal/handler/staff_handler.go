// Package handler is the transport layer: it validates input, calls a service
// and renders the result. It contains no business rules.
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/gin-gonic/gin"
)

// StaffUseCase is the slice of StaffService the handler needs.
type StaffUseCase interface {
	Create(ctx context.Context, username, password, hospitalCode string) (*domain.Staff, error)
	Login(ctx context.Context, username, password, hospitalCode string) (*service.LoginResult, error)
}

// StaffHandler serves /staff/*.
type StaffHandler struct {
	staff StaffUseCase
}

// NewStaffHandler wires the handler.
func NewStaffHandler(staff StaffUseCase) *StaffHandler {
	return &StaffHandler{staff: staff}
}

// CreateStaffRequest is the body of POST /api/v1/staff/create.
type CreateStaffRequest struct {
	Username string `json:"username" binding:"required,min=3,max=128" example:"nurse.somchai"`
	Password string `json:"password" binding:"required,min=8,max=72" example:"Str0ngPassw0rd"`
	Hospital string `json:"hospital" binding:"required,max=64" example:"hospital-a"`
}

// StaffResponse is the public view of a staff account.
type StaffResponse struct {
	ID        string    `json:"id" example:"6f5c1f2e-0f2a-4a0c-9a0b-3a1a2b3c4d5e"`
	Username  string    `json:"username" example:"nurse.somchai"`
	Hospital  string    `json:"hospital" example:"hospital-a"`
	CreatedAt time.Time `json:"created_at"`
}

// LoginRequest is the body of POST /api/v1/staff/login.
type LoginRequest struct {
	Username string `json:"username" binding:"required" example:"nurse.somchai"`
	Password string `json:"password" binding:"required" example:"Str0ngPassw0rd"`
	Hospital string `json:"hospital" binding:"required" example:"hospital-a"`
}

// LoginResponse carries the bearer token to use on protected routes.
type LoginResponse struct {
	AccessToken string        `json:"access_token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	TokenType   string        `json:"token_type" example:"Bearer"`
	ExpiresAt   time.Time     `json:"expires_at"`
	Staff       StaffResponse `json:"staff"`
}

// Create godoc
//
//	@Summary		Create a hospital staff account
//	@Description	Registers a staff member with login credentials inside an existing hospital. Usernames are unique per hospital.
//	@Tags			staff
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateStaffRequest	true	"Staff to create"
//	@Success		201		{object}	StaffResponse
//	@Failure		400		{object}	httpx.ErrorResponse	"Validation error"
//	@Failure		404		{object}	httpx.ErrorResponse	"Hospital not found"
//	@Failure		409		{object}	httpx.ErrorResponse	"Username already taken in this hospital"
//	@Router			/staff/create [post]
func (h *StaffHandler) Create(c *gin.Context) {
	var req CreateStaffRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeValidation, err.Error())
		return
	}

	staff, err := h.staff.Create(c.Request.Context(), req.Username, req.Password, req.Hospital)
	if err != nil {
		httpx.FailFromError(c, err)
		return
	}

	c.JSON(http.StatusCreated, StaffResponse{
		ID:        staff.ID,
		Username:  staff.Username,
		Hospital:  staff.HospitalCode,
		CreatedAt: staff.CreatedAt,
	})
}

// Login godoc
//
//	@Summary		Staff login
//	@Description	Authenticates a staff member and returns a JWT access token scoped to their hospital.
//	@Tags			staff
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		LoginRequest	true	"Credentials"
//	@Success		200		{object}	LoginResponse
//	@Failure		400		{object}	httpx.ErrorResponse	"Validation error"
//	@Failure		401		{object}	httpx.ErrorResponse	"Invalid username, password or hospital"
//	@Router			/staff/login [post]
func (h *StaffHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeValidation, err.Error())
		return
	}

	result, err := h.staff.Login(c.Request.Context(), req.Username, req.Password, req.Hospital)
	if err != nil {
		httpx.FailFromError(c, err)
		return
	}

	c.JSON(http.StatusOK, LoginResponse{
		AccessToken: result.Token,
		TokenType:   "Bearer",
		ExpiresAt:   result.ExpiresAt,
		Staff: StaffResponse{
			ID:        result.Staff.ID,
			Username:  result.Staff.Username,
			Hospital:  result.Staff.HospitalCode,
			CreatedAt: result.Staff.CreatedAt,
		},
	})
}
