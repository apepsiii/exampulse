package handlers

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HealthHandler handles service and database health checks.
type HealthHandler struct {
	db *sql.DB
}

// NewHealthHandler creates a new HealthHandler.
func NewHealthHandler(db *sql.DB) *HealthHandler {
	return &HealthHandler{db: db}
}

// Check verifies the database connection and returns service health.
func (h *HealthHandler) Check(c *gin.Context) {
	if err := h.db.PingContext(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "unhealthy",
			"error":  "database unreachable",
		})
		return
	}

	var journalMode string
	_ = h.db.QueryRowContext(c.Request.Context(), "PRAGMA journal_mode;").Scan(&journalMode)

	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"service":      "exampulse",
		"journal_mode": journalMode,
	})
}
