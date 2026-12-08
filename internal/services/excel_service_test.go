package services

import (
	"bytes"
	"strings"
	"testing"

	"exampulse/internal/models"

	"github.com/xuri/excelize/v2"
)

func TestGenerateClassTemplate(t *testing.T) {
	svc := NewExcelService()
	cls := models.Class{ID: 1, Name: "X - MPLB", AcademicYear: "2026/2027"}
	students := []models.Student{
		{ID: 10, ClassID: 1, FullName: "Budi Santoso", IsActive: true},
		{ID: 11, ClassID: 1, FullName: "Siti Aminah", IsActive: true},
	}

	raw, err := svc.GenerateClassTemplate(cls, students)
	if err != nil {
		t.Fatalf("GenerateClassTemplate error: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("OpenReader error: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	a1, _ := f.GetCellValue(sheet, "A1")
	if a1 != "JAWABAN" {
		t.Fatalf("expected A1=JAWABAN, got %q", a1)
	}

	b3, _ := f.GetCellValue(sheet, "B3")
	d3, _ := f.GetCellValue(sheet, "D3")
	if b3 != "Nama" || d3 != "Jawaban" {
		t.Fatalf("unexpected headers: B3=%q D3=%q", b3, d3)
	}

	b4, _ := f.GetCellValue(sheet, "B4")
	c4, _ := f.GetCellValue(sheet, "C4")
	b5, _ := f.GetCellValue(sheet, "B5")
	if b4 != "Budi Santoso" || c4 != "X - MPLB" || b5 != "Siti Aminah" {
		t.Fatalf("unexpected student rows: B4=%q C4=%q B5=%q", b4, c4, b5)
	}
}

func TestParseStudentsFromCSV(t *testing.T) {
	svc := NewExcelService()
	csvData := "NIS,Nama Lengkap\n1001,Budi Santoso\n1002,Siti Aminah\n"
	students, err := svc.ParseStudentsFromCSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatalf("ParseStudentsFromCSV error: %v", err)
	}
	if len(students) != 2 {
		t.Fatalf("expected 2 students, got %d", len(students))
	}
	if students[0].NIS != "1001" || students[0].FullName != "Budi Santoso" {
		t.Fatalf("unexpected first student: %+v", students[0])
	}

	// Headerless CSV whose first student name contains "no" ("Novianto") must NOT be skipped
	headerless := "Novianto\nTono\n"
	noHeaderStudents, err := svc.ParseStudentsFromCSV(strings.NewReader(headerless))
	if err != nil {
		t.Fatalf("ParseStudentsFromCSV headerless error: %v", err)
	}
	if len(noHeaderStudents) != 2 || noHeaderStudents[0].FullName != "Novianto" {
		t.Fatalf("expected Novianto to be preserved, got %+v", noHeaderStudents)
	}
}

func TestParseExamAnswers(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "JAWABAN")
	_ = f.SetCellValue(sheet, "B1", " abcde ")
	_ = f.SetCellValue(sheet, "A3", "No")
	_ = f.SetCellValue(sheet, "B3", "Nama")
	_ = f.SetCellValue(sheet, "C3", "Kelas")
	_ = f.SetCellValue(sheet, "D3", "Jawaban")
	_ = f.SetCellValue(sheet, "A4", 1)
	_ = f.SetCellValue(sheet, "B4", "Budi Santoso")
	_ = f.SetCellValue(sheet, "C4", "X - MPLB")
	_ = f.SetCellValue(sheet, "D4", " abcdd ")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}

	svc := NewExcelService()
	parsed, err := svc.ParseExamAnswers(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ParseExamAnswers error: %v", err)
	}
	if parsed.AnswerKey != "ABCDE" {
		t.Fatalf("expected ABCDE, got %q", parsed.AnswerKey)
	}
	if len(parsed.Rows) != 1 || parsed.Rows[0].RawAnswers != "ABCDD" {
		t.Fatalf("unexpected parsed rows: %+v", parsed.Rows)
	}
}

func TestExportExamReport(t *testing.T) {
	svc := NewExcelService()
	exam := models.Exam{
		ID:               1,
		Title:            "UTS Ganjil",
		Subject:          "Informatika",
		PGWeight:         70,
		EssayWeight:      30,
		KKM:              75,
		ReliabilityScore: 0.84,
	}
	rows := []ExportStudentRow{
		{NIS: "1001", FullName: "Budi Santoso", CorrectCount: 8, WrongCount: 2, PGScore: 80, EssayScore: 90, FinalScore: 83, IsPassed: true},
	}
	items := []models.ItemAnalysis{
		{QuestionNumber: 1, CorrectKey: "A", DifficultyIndex: 0.75, DifficultyCategory: "Mudah", DiscriminationIndex: 0.45, DiscriminationCategory: "Sangat Baik", DistractorStats: `{"A":15,"B":5}`, StatusFlag: "VALID"},
	}

	raw, err := svc.ExportExamReport(exam, "X - MPLB", "Ibu Sari", rows, items)
	if err != nil {
		t.Fatalf("ExportExamReport error: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("OpenReader error: %v", err)
	}
	defer func() { _ = f.Close() }()

	if f.GetSheetName(0) != "Rekap Nilai" || f.GetSheetName(1) != "Analisis Butir Soal" {
		t.Fatalf("unexpected sheet names: %v", f.GetSheetList())
	}

	status, _ := f.GetCellValue("Rekap Nilai", "I6")
	if status != "TUNTAS" {
		t.Fatalf("expected TUNTAS in I6, got %q", status)
	}

	summaryLabel, _ := f.GetCellValue("Rekap Nilai", "C8")
	if summaryLabel != "RINGKASAN KELAS" {
		t.Fatalf("expected RINGKASAN KELAS in C8, got %q", summaryLabel)
	}
}
