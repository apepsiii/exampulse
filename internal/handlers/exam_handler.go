package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"exampulse/internal/auth"
	"exampulse/internal/middleware"
	"exampulse/internal/models"
	"exampulse/internal/services"

	"github.com/gin-gonic/gin"
)

// ExamHandler handles exam generation, listing, and Bento dashboard detail retrieval.
type ExamHandler struct {
	db       *sql.DB
	excel    *services.ExcelService
	analyzer *services.AnalyzerService
}

// NewExamHandler creates a new ExamHandler.
func NewExamHandler(db *sql.DB, excel *services.ExcelService, analyzer *services.AnalyzerService) *ExamHandler {
	return &ExamHandler{
		db:       db,
		excel:    excel,
		analyzer: analyzer,
	}
}

// Generate parses an uploaded .xlsx answer sheet, grades students, computes item analysis & KR-20,
// and stores everything atomically in a single SQLite transaction.
func (h *ExamHandler) Generate(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	classID, err := strconv.ParseInt(strings.TrimSpace(c.PostForm("class_id")), 10, 64)
	if err != nil || classID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid class_id is required"})
		return
	}

	title := strings.TrimSpace(c.PostForm("title"))
	subject := strings.TrimSpace(c.PostForm("subject"))
	if title == "" || subject == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title and subject are required"})
		return
	}

	pgWeight := 100.0
	if raw := strings.TrimSpace(c.PostForm("pg_weight")); raw != "" {
		pgWeight, err = strconv.ParseFloat(raw, 64)
		if err != nil || pgWeight < 0 || pgWeight > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pg_weight must be between 0 and 100"})
			return
		}
	}

	essayWeight := 100.0 - pgWeight
	if raw := strings.TrimSpace(c.PostForm("essay_weight")); raw != "" {
		essayWeight, err = strconv.ParseFloat(raw, 64)
		if err != nil || essayWeight < 0 || essayWeight > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "essay_weight must be between 0 and 100"})
			return
		}
	}

	if math.Abs((pgWeight+essayWeight)-100.0) > 0.01 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "pg_weight + essay_weight must equal 100"})
		return
	}

	kkm := 75.0
	if raw := strings.TrimSpace(c.PostForm("kkm")); raw != "" {
		kkm, err = strconv.ParseFloat(raw, 64)
		if err != nil || kkm < 0 || kkm > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "kkm must be between 0 and 100"})
			return
		}
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "excel file ('file') is required"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot open uploaded file"})
		return
	}
	defer f.Close()

	parsedSheet, err := h.excel.ParseExamAnswers(f)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify class exists and load active students for name matching
	var classExists int
	if err := h.db.QueryRowContext(c.Request.Context(), `SELECT COUNT(*) FROM classes WHERE id = ?`, classID).Scan(&classExists); err != nil || classExists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	studentRows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT id, full_name FROM students WHERE class_id = ? AND is_active = 1`,
		classID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load class students"})
		return
	}
	defer studentRows.Close()

	studentByName := make(map[string]models.Student)
	for studentRows.Next() {
		var st models.Student
		if err := studentRows.Scan(&st.ID, &st.FullName); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan student"})
			return
		}
		studentByName[strings.ToLower(strings.TrimSpace(st.FullName))] = st
	}
	if err := studentRows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating students"})
		return
	}

	warnings := make([]string, 0)
	submissions := make([]services.StudentSubmission, 0, len(parsedSheet.Rows))
	seenStudent := make(map[int64]bool)

	for _, row := range parsedSheet.Rows {
		normName := strings.ToLower(strings.TrimSpace(row.Name))
		st, found := studentByName[normName]
		if !found {
			warnings = append(warnings, fmt.Sprintf("Baris %d: siswa %q tidak ditemukan di kelas ini (dilewati)", row.RowNumber, row.Name))
			continue
		}
		if seenStudent[st.ID] {
			warnings = append(warnings, fmt.Sprintf("Baris %d: siswa %q duplikat (dilewati)", row.RowNumber, row.Name))
			continue
		}
		seenStudent[st.ID] = true
		submissions = append(submissions, services.StudentSubmission{
			StudentID:  st.ID,
			FullName:   st.FullName,
			RawAnswers: row.RawAnswers,
		})
	}

	if len(submissions) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":    "no uploaded rows matched active students in the selected class",
			"warnings": warnings,
		})
		return
	}

	analysis, err := h.analyzer.Analyze(parsedSheet.AnswerKey, submissions, pgWeight, kkm)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	warnings = append(warnings, analysis.Warnings...)

	// Persist exam, exam_results, and item_analyses in a single atomic transaction
	tx, err := h.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start transaction"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(
		c.Request.Context(),
		`INSERT INTO exams (teacher_id, class_id, title, subject, answer_key, total_questions, pg_weight, essay_weight, kkm, reliability_score)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		claims.UserID,
		classID,
		title,
		subject,
		analysis.AnswerKey,
		analysis.TotalQuestions,
		pgWeight,
		essayWeight,
		kkm,
		analysis.ReliabilityScore,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to insert exam"})
		return
	}

	examID, err := res.LastInsertId()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve exam id"})
		return
	}

	resStmt, err := tx.PrepareContext(
		c.Request.Context(),
		`INSERT INTO exam_results (exam_id, student_id, raw_answers, correct_count, wrong_count, pg_score, essay_score, final_score, is_passed)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare exam_results insert"})
		return
	}
	defer resStmt.Close()

	for _, r := range analysis.Results {
		if _, err := resStmt.ExecContext(
			c.Request.Context(),
			examID,
			r.StudentID,
			r.RawAnswers,
			r.CorrectCount,
			r.WrongCount,
			r.PGScore,
			r.EssayScore,
			r.FinalScore,
			r.IsPassed,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to insert exam result"})
			return
		}
	}

	itemStmt, err := tx.PrepareContext(
		c.Request.Context(),
		`INSERT INTO item_analyses (exam_id, question_number, correct_key, difficulty_index, difficulty_category, discrimination_index, discrimination_category, distractor_stats, status_flag)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare item_analyses insert"})
		return
	}
	defer itemStmt.Close()

	for _, item := range analysis.ItemAnalyses {
		if _, err := itemStmt.ExecContext(
			c.Request.Context(),
			examID,
			item.QuestionNumber,
			item.CorrectKey,
			item.DifficultyIndex,
			item.DifficultyCategory,
			item.DiscriminationIndex,
			item.DiscriminationCategory,
			item.DistractorStats,
			item.StatusFlag,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to insert item analysis"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to commit exam analysis"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"exam_id":           examID,
		"total_questions":   analysis.TotalQuestions,
		"student_count":     len(analysis.Results),
		"reliability_score": analysis.ReliabilityScore,
		"warnings":          warnings,
	})
}

type examListItem struct {
	ID               int64     `json:"id"`
	TeacherID        int64     `json:"teacher_id"`
	TeacherName      string    `json:"teacher_name"`
	ClassID          int64     `json:"class_id"`
	ClassName        string    `json:"class_name"`
	Title            string    `json:"title"`
	Subject          string    `json:"subject"`
	TotalQuestions   int       `json:"total_questions"`
	PGWeight         float64   `json:"pg_weight"`
	EssayWeight      float64   `json:"essay_weight"`
	KKM              float64   `json:"kkm"`
	ReliabilityScore float64   `json:"reliability_score"`
	StudentCount     int       `json:"student_count"`
	CreatedAt        time.Time `json:"created_at"`
}

// List returns exam sessions (teachers see their own; admins see all).
func (h *ExamHandler) List(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	query := `
		SELECT e.id, e.teacher_id, u.name, e.class_id, c.name, e.title, e.subject,
		       e.total_questions, e.pg_weight, e.essay_weight, e.kkm, e.reliability_score,
		       COUNT(er.id) AS student_count, e.created_at
		FROM exams e
		JOIN users u ON u.id = e.teacher_id
		JOIN classes c ON c.id = e.class_id
		LEFT JOIN exam_results er ON er.exam_id = e.id
	`
	var args []any
	if claims.Role != models.RoleAdmin {
		query += ` WHERE e.teacher_id = ? `
		args = append(args, claims.UserID)
	}
	query += ` GROUP BY e.id ORDER BY e.created_at DESC, e.id DESC `

	rows, err := h.db.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query exams"})
		return
	}
	defer rows.Close()

	exams := make([]examListItem, 0)
	for rows.Next() {
		var item examListItem
		if err := rows.Scan(
			&item.ID, &item.TeacherID, &item.TeacherName, &item.ClassID, &item.ClassName,
			&item.Title, &item.Subject, &item.TotalQuestions, &item.PGWeight, &item.EssayWeight,
			&item.KKM, &item.ReliabilityScore, &item.StudentCount, &item.CreatedAt,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan exam"})
			return
		}
		exams = append(exams, item)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating exams"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"exams": exams})
}

type examMeta struct {
	Exam        models.Exam
	TeacherName string
	ClassName   string
}

func (h *ExamHandler) loadExamWithAccess(c *gin.Context, examID int64, claims *auth.Claims) (*examMeta, bool) {
	var meta examMeta
	err := h.db.QueryRowContext(
		c.Request.Context(),
		`SELECT e.id, e.teacher_id, u.name, e.class_id, c.name, e.title, e.subject, e.answer_key,
		        e.total_questions, e.pg_weight, e.essay_weight, e.kkm, e.reliability_score, e.created_at
		 FROM exams e
		 JOIN users u ON u.id = e.teacher_id
		 JOIN classes c ON c.id = e.class_id
		 WHERE e.id = ?`,
		examID,
	).Scan(
		&meta.Exam.ID, &meta.Exam.TeacherID, &meta.TeacherName, &meta.Exam.ClassID, &meta.ClassName,
		&meta.Exam.Title, &meta.Exam.Subject, &meta.Exam.AnswerKey, &meta.Exam.TotalQuestions,
		&meta.Exam.PGWeight, &meta.Exam.EssayWeight, &meta.Exam.KKM, &meta.Exam.ReliabilityScore, &meta.Exam.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam"})
		return nil, false
	}

	if claims.Role != models.RoleAdmin && meta.Exam.TeacherID != claims.UserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "you do not have access to this exam"})
		return nil, false
	}

	return &meta, true
}

func (h *ExamHandler) loadExamItems(c *gin.Context, examID int64) ([]models.ItemAnalysis, bool) {
	itemRows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT id, exam_id, question_number, correct_key, difficulty_index, difficulty_category,
		        discrimination_index, discrimination_category, distractor_stats, status_flag
		 FROM item_analyses
		 WHERE exam_id = ?
		 ORDER BY question_number ASC`,
		examID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load item analyses"})
		return nil, false
	}
	defer itemRows.Close()

	items := make([]models.ItemAnalysis, 0)
	for itemRows.Next() {
		var it models.ItemAnalysis
		if err := itemRows.Scan(
			&it.ID, &it.ExamID, &it.QuestionNumber, &it.CorrectKey,
			&it.DifficultyIndex, &it.DifficultyCategory,
			&it.DiscriminationIndex, &it.DiscriminationCategory,
			&it.DistractorStats, &it.StatusFlag,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan item analysis"})
			return nil, false
		}
		items = append(items, it)
	}
	if err := itemRows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating item analyses"})
		return nil, false
	}
	return items, true
}

type studentResultDetail struct {
	models.ExamResult
	NIS      string `json:"nis"`
	FullName string `json:"full_name"`
}

type examSummaryKPI struct {
	AverageScore            float64 `json:"average_score"`
	HighestScore            float64 `json:"highest_score"`
	LowestScore             float64 `json:"lowest_score"`
	TotalStudents           int     `json:"total_students"`
	PassedCount             int     `json:"passed_count"`
	RemedialCount           int     `json:"remedial_count"`
	PassRatePercent         float64 `json:"pass_rate_percent"`
	ReliabilityLabel        string  `json:"reliability_label"`
	EasyCount               int     `json:"easy_count"`
	MediumCount             int     `json:"medium_count"`
	HardCount               int     `json:"hard_count"`
}

// GetDetail returns the full Bento Box dashboard payload for an exam.
func (h *ExamHandler) GetDetail(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	examID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || examID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam id"})
		return
	}

	meta, ok := h.loadExamWithAccess(c, examID, claims)
	if !ok {
		return
	}
	exam := meta.Exam
	teacherName := meta.TeacherName
	className := meta.ClassName

	resRows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT er.id, er.exam_id, er.student_id, COALESCE(s.nis, ''), s.full_name,
		        er.raw_answers, er.correct_count, er.wrong_count, er.pg_score,
		        er.essay_score, er.final_score, er.is_passed, er.updated_at
		 FROM exam_results er
		 JOIN students s ON s.id = er.student_id
		 WHERE er.exam_id = ?
		 ORDER BY s.full_name ASC`,
		examID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam results"})
		return
	}
	defer resRows.Close()

	results := make([]studentResultDetail, 0)
	var sumScore, highest, lowest float64
	passed := 0

	for resRows.Next() {
		var r studentResultDetail
		if err := resRows.Scan(
			&r.ID, &r.ExamID, &r.StudentID, &r.NIS, &r.FullName,
			&r.RawAnswers, &r.CorrectCount, &r.WrongCount, &r.PGScore,
			&r.EssayScore, &r.FinalScore, &r.IsPassed, &r.UpdatedAt,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan exam result"})
			return
		}
		if len(results) == 0 {
			highest = r.FinalScore
			lowest = r.FinalScore
		} else {
			if r.FinalScore > highest {
				highest = r.FinalScore
			}
			if r.FinalScore < lowest {
				lowest = r.FinalScore
			}
		}
		sumScore += r.FinalScore
		if r.IsPassed {
			passed++
		}
		results = append(results, r)
	}
	if err := resRows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating exam results"})
		return
	}

	items, ok := h.loadExamItems(c, examID)
	if !ok {
		return
	}

	smartInsights := make([]models.ItemAnalysis, 0)
	easyCount, mediumCount, hardCount := 0, 0, 0
	for _, it := range items {
		switch it.DifficultyCategory {
		case "Mudah":
			easyCount++
		case "Sedang":
			mediumCount++
		case "Sukar":
			hardCount++
		}
		if it.StatusFlag != "VALID" {
			smartInsights = append(smartInsights, it)
		}
	}

	totalStudents := len(results)
	avg := 0.0
	passRate := 0.0
	if totalStudents > 0 {
		avg = math.Round((sumScore/float64(totalStudents))*100) / 100
		passRate = math.Round((float64(passed)/float64(totalStudents))*10000) / 100
	}

	c.JSON(http.StatusOK, gin.H{
		"exam": gin.H{
			"id":                exam.ID,
			"teacher_id":        exam.TeacherID,
			"teacher_name":      teacherName,
			"class_id":          exam.ClassID,
			"class_name":        className,
			"title":             exam.Title,
			"subject":           exam.Subject,
			"answer_key":        exam.AnswerKey,
			"total_questions":   exam.TotalQuestions,
			"pg_weight":         exam.PGWeight,
			"essay_weight":      exam.EssayWeight,
			"kkm":               exam.KKM,
			"reliability_score": exam.ReliabilityScore,
			"created_at":        exam.CreatedAt,
		},
		"summary": examSummaryKPI{
			AverageScore:     avg,
			HighestScore:     highest,
			LowestScore:      lowest,
			TotalStudents:    totalStudents,
			PassedCount:      passed,
			RemedialCount:    totalStudents - passed,
			PassRatePercent:  passRate,
			ReliabilityLabel: services.InterpretReliability(exam.ReliabilityScore),
			EasyCount:        easyCount,
			MediumCount:      mediumCount,
			HardCount:        hardCount,
		},
		"smart_insights": smartInsights,
		"results":        results,
		"item_analyses":  items,
	})
}

// Delete removes an exam session and its cascaded results and item analyses.
func (h *ExamHandler) Delete(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	examID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || examID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam id"})
		return
	}

	var teacherID int64
	err = h.db.QueryRowContext(c.Request.Context(), `SELECT teacher_id FROM exams WHERE id = ?`, examID).Scan(&teacherID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam"})
		return
	}

	if claims.Role != models.RoleAdmin && teacherID != claims.UserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "you do not have permission to delete this exam"})
		return
	}

	if _, err := h.db.ExecContext(c.Request.Context(), `DELETE FROM exams WHERE id = ?`, examID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete exam"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "exam deleted"})
}

type updateEssayRequest struct {
	EssayScore *float64 `json:"essay_score" binding:"required"`
}

// UpdateEssayScore updates a student's manual essay score (0-100), recalculates final_score and is_passed,
// and returns the updated student result.
func (h *ExamHandler) UpdateEssayScore(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	examID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || examID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam id"})
		return
	}

	studentID, err := strconv.ParseInt(c.Param("student_id"), 10, 64)
	if err != nil || studentID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student id"})
		return
	}

	var req updateEssayRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.EssayScore == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid essay_score is required"})
		return
	}
	if *req.EssayScore < 0 || *req.EssayScore > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "essay_score must be between 0 and 100"})
		return
	}

	meta, ok := h.loadExamWithAccess(c, examID, claims)
	if !ok {
		return
	}
	pgWeight := meta.Exam.PGWeight
	essayWeight := meta.Exam.EssayWeight
	kkm := meta.Exam.KKM

	var pgScore float64
	err = h.db.QueryRowContext(
		c.Request.Context(),
		`SELECT pg_score FROM exam_results WHERE exam_id = ? AND student_id = ?`,
		examID, studentID,
	).Scan(&pgScore)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student result not found for this exam"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student result"})
		return
	}

	essayScore := math.Round(*req.EssayScore*100) / 100
	finalScore := math.Round(((pgScore*(pgWeight/100.0))+(essayScore*(essayWeight/100.0)))*100) / 100
	isPassed := finalScore >= kkm

	_, err = h.db.ExecContext(
		c.Request.Context(),
		`UPDATE exam_results
		 SET essay_score = ?, final_score = ?, is_passed = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE exam_id = ? AND student_id = ?`,
		essayScore, finalScore, isPassed, examID, studentID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update essay score"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"exam_id":     examID,
		"student_id":  studentID,
		"pg_score":    pgScore,
		"essay_score": essayScore,
		"final_score": finalScore,
		"is_passed":   isPassed,
	})
}

// Export streams a 2-sheet .xlsx report containing student scores and item analysis.
func (h *ExamHandler) Export(c *gin.Context) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	examID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || examID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam id"})
		return
	}

	meta, ok := h.loadExamWithAccess(c, examID, claims)
	if !ok {
		return
	}
	exam := meta.Exam
	teacherName := meta.TeacherName
	className := meta.ClassName

	resRows, err := h.db.QueryContext(
		c.Request.Context(),
		`SELECT COALESCE(s.nis, ''), s.full_name, er.correct_count, er.wrong_count,
		        er.pg_score, er.essay_score, er.final_score, er.is_passed
		 FROM exam_results er
		 JOIN students s ON s.id = er.student_id
		 WHERE er.exam_id = ?
		 ORDER BY s.full_name ASC`,
		examID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam results"})
		return
	}
	defer resRows.Close()

	exportRows := make([]services.ExportStudentRow, 0)
	for resRows.Next() {
		var r services.ExportStudentRow
		if err := resRows.Scan(
			&r.NIS, &r.FullName, &r.CorrectCount, &r.WrongCount,
			&r.PGScore, &r.EssayScore, &r.FinalScore, &r.IsPassed,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan exam result"})
			return
		}
		exportRows = append(exportRows, r)
	}
	if err := resRows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error iterating exam results"})
		return
	}

	items, ok := h.loadExamItems(c, examID)
	if !ok {
		return
	}

	data, err := h.excel.ExportExamReport(exam, className, teacherName, exportRows, items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate report"})
		return
	}

	safeTitle := nonAlnumRe.ReplaceAllString(strings.ReplaceAll(exam.Title, " ", "_"), "")
	if safeTitle == "" {
		safeTitle = fmt.Sprintf("exam_%d", exam.ID)
	}
	filename := fmt.Sprintf("laporan_%s.xlsx", safeTitle)

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}
