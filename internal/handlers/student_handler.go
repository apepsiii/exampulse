package handlers

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"exampulse/internal/models"
	"exampulse/internal/services"

	"github.com/gin-gonic/gin"
)

// StudentHandler handles student listing, CRUD, and bulk import.
type StudentHandler struct {
	db    *sql.DB
	excel *services.ExcelService
}

// NewStudentHandler creates a new StudentHandler.
func NewStudentHandler(db *sql.DB, excel *services.ExcelService) *StudentHandler {
	return &StudentHandler{db: db, excel: excel}
}

// ListByClass returns students belonging to a class.
func (h *StudentHandler) ListByClass(c *gin.Context) {
	classID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || classID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	rows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT id, class_id, COALESCE(nis, ''), full_name, is_active, created_at
		 FROM students
		 WHERE class_id = ?
		 ORDER BY full_name ASC`,
		classID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query students"})
		return
	}
	defer rows.Close()

	students := make([]models.Student, 0)
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.ClassID, &s.NIS, &s.FullName, &s.IsActive, &s.CreatedAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan student"})
			return
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating students"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"students": students})
}

type createStudentRequest struct {
	NIS      string `json:"nis"`
	FullName string `json:"full_name" binding:"required"`
}

// Create adds a single active student to a class.
func (h *StudentHandler) Create(c *gin.Context) {
	classID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || classID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	var req createStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "full_name is required"})
		return
	}

	nis := strings.TrimSpace(req.NIS)
	fullName := strings.TrimSpace(req.FullName)

	res, err := h.db.ExecContext(
		c.Request.Context(),
		`INSERT INTO students (class_id, nis, full_name, is_active) VALUES (?, ?, ?, 1)`,
		classID, nis, fullName,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create student"})
		return
	}

	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{
		"student": models.Student{
			ID:       id,
			ClassID:  classID,
			NIS:      nis,
			FullName: fullName,
			IsActive: true,
		},
	})
}

type bulkImportJSONRequest struct {
	Students []createStudentRequest `json:"students" binding:"required,min=1"`
}

// Import bulk-inserts students into a class from either an uploaded .xlsx/.csv file ("file" field)
// or a JSON body containing a "students" array.
func (h *StudentHandler) Import(c *gin.Context) {
	classID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || classID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	var exists int
	if err := h.db.QueryRowContext(c.Request.Context(), `SELECT COUNT(*) FROM classes WHERE id = ?`, classID).Scan(&exists); err != nil || exists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	var imported []services.ImportedStudent

	contentType := c.ContentType()
	if strings.Contains(contentType, "multipart/form-data") {
		fileHeader, err := c.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required for multipart upload"})
			return
		}

		f, err := fileHeader.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cannot open uploaded file"})
			return
		}
		defer f.Close()

		ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
		switch ext {
		case ".xlsx":
			imported, err = h.excel.ParseStudentsFromExcel(f)
		case ".csv":
			imported, err = h.excel.ParseStudentsFromCSV(f)
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "supported formats are .xlsx and .csv"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to parse student file: " + err.Error()})
			return
		}
	} else {
		var req bulkImportJSONRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "provide multipart 'file' (.xlsx/.csv) or JSON 'students' array"})
			return
		}
		for _, s := range req.Students {
			name := strings.TrimSpace(s.FullName)
			if name != "" {
				imported = append(imported, services.ImportedStudent{
					NIS:      strings.TrimSpace(s.NIS),
					FullName: name,
				})
			}
		}
	}

	if len(imported) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no valid student rows found"})
		return
	}

	tx, err := h.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to begin transaction"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(c.Request.Context(), `INSERT INTO students (class_id, nis, full_name, is_active) VALUES (?, ?, ?, 1)`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare insert"})
		return
	}
	defer stmt.Close()

	for _, st := range imported {
		if _, err := stmt.ExecContext(c.Request.Context(), classID, st.NIS, st.FullName); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to insert student"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to commit import"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"imported_count": len(imported),
		"class_id":       classID,
	})
}

type updateStudentRequest struct {
	ClassID  *int64 `json:"class_id"`
	NIS      string `json:"nis"`
	FullName string `json:"full_name" binding:"required"`
	IsActive *bool  `json:"is_active"`
}

// Update modifies a student's details or active status.
func (h *StudentHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student id"})
		return
	}

	var req updateStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "full_name is required"})
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var res sql.Result
	if req.ClassID != nil && *req.ClassID > 0 {
		res, err = h.db.ExecContext(
			c.Request.Context(),
			`UPDATE students SET class_id = ?, nis = ?, full_name = ?, is_active = ? WHERE id = ?`,
			*req.ClassID, strings.TrimSpace(req.NIS), strings.TrimSpace(req.FullName), isActive, id,
		)
	} else {
		res, err = h.db.ExecContext(
			c.Request.Context(),
			`UPDATE students SET nis = ?, full_name = ?, is_active = ? WHERE id = ?`,
			strings.TrimSpace(req.NIS), strings.TrimSpace(req.FullName), isActive, id,
		)
	}

	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target class_id not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update student"})
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "student updated"})
}

// Delete removes a student record.
func (h *StudentHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student id"})
		return
	}

	res, err := h.db.ExecContext(c.Request.Context(), `DELETE FROM students WHERE id = ?`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete student"})
		return
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "student deleted"})
}
