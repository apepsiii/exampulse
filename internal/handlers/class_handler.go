package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"exampulse/internal/models"
	"exampulse/internal/services"

	"github.com/gin-gonic/gin"
)

var nonAlnumRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// ClassHandler manages master classes and dynamic Excel template generation.
type ClassHandler struct {
	db    *sql.DB
	excel *services.ExcelService
}

// NewClassHandler creates a new ClassHandler.
func NewClassHandler(db *sql.DB, excel *services.ExcelService) *ClassHandler {
	return &ClassHandler{db: db, excel: excel}
}

type classResponse struct {
	models.Class
	StudentCount int `json:"student_count"`
}

// List returns all classes along with active student counts.
func (h *ClassHandler) List(c *gin.Context) {
	rows, err := h.db.QueryContext(c.Request.Context(), `
		SELECT c.id, c.name, c.academic_year, c.created_at,
		       COALESCE(SUM(CASE WHEN s.is_active = 1 THEN 1 ELSE 0 END), 0) AS student_count
		FROM classes c
		LEFT JOIN students s ON s.class_id = c.id
		GROUP BY c.id
		ORDER BY c.name ASC
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query classes"})
		return
	}
	defer rows.Close()

	classes := make([]classResponse, 0)
	for rows.Next() {
		var cr classResponse
		if err := rows.Scan(&cr.ID, &cr.Name, &cr.AcademicYear, &cr.CreatedAt, &cr.StudentCount); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan class"})
			return
		}
		classes = append(classes, cr)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating classes"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"classes": classes})
}

type upsertClassRequest struct {
	Name         string `json:"name" binding:"required"`
	AcademicYear string `json:"academic_year" binding:"required"`
}

// Create inserts a new class.
func (h *ClassHandler) Create(c *gin.Context) {
	var req upsertClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and academic_year are required"})
		return
	}

	name := strings.TrimSpace(req.Name)
	year := strings.TrimSpace(req.AcademicYear)

	res, err := h.db.ExecContext(
		c.Request.Context(),
		`INSERT INTO classes (name, academic_year) VALUES (?, ?)`,
		name, year,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "class name already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create class"})
		return
	}

	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{
		"class": models.Class{
			ID:           id,
			Name:         name,
			AcademicYear: year,
		},
	})
}

// Update modifies a class's name or academic year.
func (h *ClassHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	var req upsertClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and academic_year are required"})
		return
	}

	res, err := h.db.ExecContext(
		c.Request.Context(),
		`UPDATE classes SET name = ?, academic_year = ? WHERE id = ?`,
		strings.TrimSpace(req.Name), strings.TrimSpace(req.AcademicYear), id,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "class name already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update class"})
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "class updated"})
}

// Delete removes a class if no students or exams reference it.
func (h *ClassHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	res, err := h.db.ExecContext(c.Request.Context(), `DELETE FROM classes WHERE id = ?`, id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot delete class with existing students or exams"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete class"})
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "class deleted"})
}

// DownloadTemplate streams an .xlsx template pre-populated with active students of the class.
func (h *ClassHandler) DownloadTemplate(c *gin.Context) {
	classID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || classID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	var cls models.Class
	err = h.db.QueryRowContext(
		c.Request.Context(),
		`SELECT id, name, academic_year, created_at FROM classes WHERE id = ?`,
		classID,
	).Scan(&cls.ID, &cls.Name, &cls.AcademicYear, &cls.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load class"})
		return
	}

	rows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT id, class_id, COALESCE(nis, ''), full_name, is_active, created_at
		 FROM students
		 WHERE class_id = ? AND is_active = 1
		 ORDER BY full_name ASC`,
		classID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load students"})
		return
	}
	defer rows.Close()

	students := make([]models.Student, 0)
	for rows.Next() {
		var st models.Student
		if err := rows.Scan(&st.ID, &st.ClassID, &st.NIS, &st.FullName, &st.IsActive, &st.CreatedAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan student"})
			return
		}
		students = append(students, st)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating students"})
		return
	}

	data, err := h.excel.GenerateClassTemplate(cls, students)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate template"})
		return
	}

	safeName := nonAlnumRe.ReplaceAllString(strings.ReplaceAll(cls.Name, " ", "_"), "")
	if safeName == "" {
		safeName = fmt.Sprintf("class_%d", cls.ID)
	}
	filename := fmt.Sprintf("template_%s.xlsx", safeName)

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}
