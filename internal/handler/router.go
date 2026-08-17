package handler

import (
	"log/slog"
	"net/http"

	"github.com/agnos-assignment/hospital-middleware/internal/docs"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/middleware"
	"github.com/gin-gonic/gin"
)

// RouterDeps are everything the HTTP layer needs to be assembled.
type RouterDeps struct {
	Logger      *slog.Logger
	TokenParser middleware.TokenParser
	Staff       *StaffHandler
	Patient     *PatientHandler
	Health      *HealthHandler
}

// NewRouter builds the gin engine with all routes and middleware attached.
func NewRouter(deps RouterDeps) *gin.Engine {
	router := gin.New()
	router.Use(middleware.RequestID(), middleware.Logger(deps.Logger), middleware.Recovery(deps.Logger))

	router.NoRoute(func(c *gin.Context) {
		httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "route not found")
	})

	// Probes and documentation sit outside the versioned API surface.
	router.GET("/healthz", deps.Health.Live)
	router.GET("/readyz", deps.Health.Ready)
	docs.Register(router)

	registerAPI(router.Group("/api/v1"), deps)
	// The assignment names the routes without a version prefix. Mounting the
	// same handlers at the root keeps those literal paths working while
	// /api/v1 stays the canonical, versioned surface.
	registerAPI(router.Group(""), deps)

	return router
}

// registerAPI mounts the business routes under the given group.
func registerAPI(group *gin.RouterGroup, deps RouterDeps) {
	staff := group.Group("/staff")
	{
		staff.POST("/create", deps.Staff.Create)
		staff.POST("/login", deps.Staff.Login)
	}

	patient := group.Group("/patient", middleware.Auth(deps.TokenParser))
	{
		patient.POST("/search", deps.Patient.Search)
		patient.GET("/search/:id", deps.Patient.SyncFromHIS)
	}
}
