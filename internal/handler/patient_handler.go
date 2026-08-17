package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/middleware"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/gin-gonic/gin"
)

// PatientUseCase is the slice of PatientService the handler needs.
type PatientUseCase interface {
	Search(ctx context.Context, filter domain.PatientSearchFilter) ([]domain.Patient, error)
	SyncFromHIS(ctx context.Context, hospitalID, identifier string) (*domain.Patient, error)
}

// PatientHandler serves /patient/*.
type PatientHandler struct {
	patients PatientUseCase
}

// NewPatientHandler wires the handler.
func NewPatientHandler(patients PatientUseCase) *PatientHandler {
	return &PatientHandler{patients: patients}
}

// SearchPatientRequest is the body of POST /api/v1/patient/search. Every field
// is optional, but at least one must be present. The hospital is intentionally
// absent: it is taken from the caller's token.
type SearchPatientRequest struct {
	NationalID  string `json:"national_id" example:"1102003456789"`
	PassportID  string `json:"passport_id" example:"AA1234567"`
	FirstName   string `json:"first_name" example:"somchai"`
	MiddleName  string `json:"middle_name" example:""`
	LastName    string `json:"last_name" example:"jaidee"`
	DateOfBirth string `json:"date_of_birth" example:"1990-05-21"`
	PhoneNumber string `json:"phone_number" example:"0812345678"`
	Email       string `json:"email" example:"somchai@example.com"`
	Limit       int    `json:"limit" example:"20"`
	Offset      int    `json:"offset" example:"0"`
}

// PatientResponse is the public view of a patient record.
type PatientResponse struct {
	ID           string  `json:"id"`
	HospitalID   string  `json:"hospital_id"`
	PatientHN    string  `json:"patient_hn"`
	FirstNameTH  *string `json:"first_name_th"`
	MiddleNameTH *string `json:"middle_name_th"`
	LastNameTH   *string `json:"last_name_th"`
	FirstNameEN  *string `json:"first_name_en"`
	MiddleNameEN *string `json:"middle_name_en"`
	LastNameEN   *string `json:"last_name_en"`
	DateOfBirth  *string `json:"date_of_birth" example:"1990-05-21"`
	NationalID   *string `json:"national_id"`
	PassportID   *string `json:"passport_id"`
	PhoneNumber  *string `json:"phone_number"`
	Email        *string `json:"email"`
	Gender       *string `json:"gender" enums:"M,F"`
}

// SearchPatientResponse wraps the result set with its size.
type SearchPatientResponse struct {
	Count int               `json:"count" example:"1"`
	Data  []PatientResponse `json:"data"`
}

// Search godoc
//
//	@Summary		Search patients in the caller's hospital
//	@Description	Returns patients matching every supplied criterion. Results are always restricted to the hospital of the authenticated staff member. At least one criterion is required.
//	@Tags			patient
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			payload	body		SearchPatientRequest	true	"Search criteria (all fields optional, at least one required)"
//	@Success		200		{object}	SearchPatientResponse
//	@Failure		400		{object}	httpx.ErrorResponse	"Validation error or empty criteria"
//	@Failure		401		{object}	httpx.ErrorResponse	"Missing or invalid token"
//	@Router			/patient/search [post]
func (h *PatientHandler) Search(c *gin.Context) {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "authentication is required")
		return
	}

	var req SearchPatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeValidation, err.Error())
		return
	}

	filter := domain.PatientSearchFilter{
		HospitalID:  claims.HospitalID,
		NationalID:  req.NationalID,
		PassportID:  req.PassportID,
		FirstName:   req.FirstName,
		MiddleName:  req.MiddleName,
		LastName:    req.LastName,
		PhoneNumber: req.PhoneNumber,
		Email:       req.Email,
		Limit:       req.Limit,
		Offset:      req.Offset,
	}

	if req.DateOfBirth != "" {
		dob, err := service.ParseDate(req.DateOfBirth)
		if err != nil {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeValidation,
				"date_of_birth must be formatted as YYYY-MM-DD")
			return
		}
		filter.DateOfBirth = &dob
	}

	patients, err := h.patients.Search(c.Request.Context(), filter)
	if err != nil {
		httpx.FailFromError(c, err)
		return
	}

	data := make([]PatientResponse, 0, len(patients))
	for i := range patients {
		data = append(data, toPatientResponse(&patients[i]))
	}
	c.JSON(http.StatusOK, SearchPatientResponse{Count: len(data), Data: data})
}

// SyncFromHIS godoc
//
//	@Summary		Fetch a patient from the hospital HIS and store it locally
//	@Description	Calls the hospital's HIS (Hospital A: GET /patient/search/{id}) with a national id or passport id, stores the record under the caller's hospital and returns it.
//	@Tags			patient
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"national_id or passport_id"
//	@Success		200	{object}	PatientResponse
//	@Failure		401	{object}	httpx.ErrorResponse	"Missing or invalid token"
//	@Failure		404	{object}	httpx.ErrorResponse	"Patient not found in the HIS"
//	@Failure		502	{object}	httpx.ErrorResponse	"HIS unavailable"
//	@Router			/patient/search/{id} [get]
func (h *PatientHandler) SyncFromHIS(c *gin.Context) {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "authentication is required")
		return
	}

	patient, err := h.patients.SyncFromHIS(c.Request.Context(), claims.HospitalID, c.Param("id"))
	if err != nil {
		httpx.FailFromError(c, err)
		return
	}
	c.JSON(http.StatusOK, toPatientResponse(patient))
}

func toPatientResponse(p *domain.Patient) PatientResponse {
	resp := PatientResponse{
		ID:           p.ID,
		HospitalID:   p.HospitalID,
		PatientHN:    p.HN,
		FirstNameTH:  p.FirstNameTH,
		MiddleNameTH: p.MiddleNameTH,
		LastNameTH:   p.LastNameTH,
		FirstNameEN:  p.FirstNameEN,
		MiddleNameEN: p.MiddleNameEN,
		LastNameEN:   p.LastNameEN,
		NationalID:   p.NationalID,
		PassportID:   p.PassportID,
		PhoneNumber:  p.PhoneNumber,
		Email:        p.Email,
		Gender:       p.Gender,
	}
	if p.DateOfBirth != nil {
		formatted := p.DateOfBirth.Format(time.DateOnly)
		resp.DateOfBirth = &formatted
	}
	return resp
}
