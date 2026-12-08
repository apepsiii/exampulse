package models

import "time"

const (
	RoleAdmin   = "admin"
	RoleTeacher = "teacher"
)

// User represents an admin or teacher account.
type User struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// Class represents a school class (e.g., "X - MPLB").
type Class struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	AcademicYear string    `json:"academic_year"`
	CreatedAt    time.Time `json:"created_at"`
}

// Student represents a student belonging to a class.
type Student struct {
	ID        int64     `json:"id"`
	ClassID   int64     `json:"class_id"`
	NIS       string    `json:"nis"`
	FullName  string    `json:"full_name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// Exam represents an exam session header and configuration.
type Exam struct {
	ID               int64     `json:"id"`
	TeacherID        int64     `json:"teacher_id"`
	ClassID          int64     `json:"class_id"`
	Title            string    `json:"title"`
	Subject          string    `json:"subject"`
	AnswerKey        string    `json:"answer_key"`
	TotalQuestions   int       `json:"total_questions"`
	PGWeight         float64   `json:"pg_weight"`
	EssayWeight      float64   `json:"essay_weight"`
	KKM              float64   `json:"kkm"`
	ReliabilityScore float64   `json:"reliability_score"`
	CreatedAt        time.Time `json:"created_at"`
}

// ExamResult stores a student's grading result for an exam.
type ExamResult struct {
	ID           int64     `json:"id"`
	ExamID       int64     `json:"exam_id"`
	StudentID    int64     `json:"student_id"`
	RawAnswers   string    `json:"raw_answers"`
	CorrectCount int       `json:"correct_count"`
	WrongCount   int       `json:"wrong_count"`
	PGScore      float64   `json:"pg_score"`
	EssayScore   float64   `json:"essay_score"`
	FinalScore   float64   `json:"final_score"`
	IsPassed     bool      `json:"is_passed"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ItemAnalysis stores classical test theory metrics for one question in an exam.
type ItemAnalysis struct {
	ID                     int64   `json:"id"`
	ExamID                 int64   `json:"exam_id"`
	QuestionNumber         int     `json:"question_number"`
	CorrectKey             string  `json:"correct_key"`
	DifficultyIndex        float64 `json:"difficulty_index"`
	DifficultyCategory     string  `json:"difficulty_category"`
	DiscriminationIndex    float64 `json:"discrimination_index"`
	DiscriminationCategory string  `json:"discrimination_category"`
	DistractorStats        string  `json:"distractor_stats"`
	StatusFlag             string  `json:"status_flag"`
}
