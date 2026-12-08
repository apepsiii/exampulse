package services

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"exampulse/internal/models"

	"github.com/xuri/excelize/v2"
)

// ExcelService handles generating exam templates and importing student rosters.
type ExcelService struct{}

// NewExcelService creates a new ExcelService.
func NewExcelService() *ExcelService {
	return &ExcelService{}
}

// GenerateClassTemplate builds an .xlsx workbook matching the PRD specification:
// Row 1: A1="JAWABAN", B1="" (answer key input)
// Row 2: blank
// Row 3: No | Nama | Kelas | Jawaban
// Row 4+: active students of the class
func (s *ExcelService) GenerateClassTemplate(class models.Class, students []models.Student) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Template"
	defaultSheet := f.GetSheetName(0)
	if err := f.SetSheetName(defaultSheet, sheet); err != nil {
		return nil, fmt.Errorf("rename sheet: %w", err)
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#1E293B"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create header style: %w", err)
	}

	keyLabelStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#0F172A"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#E2E8F0"}, Pattern: 1},
	})
	if err != nil {
		return nil, fmt.Errorf("create key label style: %w", err)
	}

	keyInputStyle, err := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#FEF9C3"}, Pattern: 1},
	})
	if err != nil {
		return nil, fmt.Errorf("create key input style: %w", err)
	}

	// Row 1: Answer key row
	_ = f.SetCellValue(sheet, "A1", "JAWABAN")
	_ = f.SetCellStyle(sheet, "A1", "A1", keyLabelStyle)
	_ = f.SetCellValue(sheet, "B1", "")
	_ = f.SetCellStyle(sheet, "B1", "B1", keyInputStyle)

	// Row 3: Table headers
	headers := []string{"No", "Nama", "Kelas", "Jawaban"}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 3)
		_ = f.SetCellValue(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// Row 4+: Student list
	for i, st := range students {
		row := i + 4
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), i+1)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), st.FullName)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", row), class.Name)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", row), "")
	}

	// Reasonable column widths
	_ = f.SetColWidth(sheet, "A", "A", 12)
	_ = f.SetColWidth(sheet, "B", "B", 34)
	_ = f.SetColWidth(sheet, "C", "C", 18)
	_ = f.SetColWidth(sheet, "D", "D", 45)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write workbook: %w", err)
	}
	return buf.Bytes(), nil
}

// ImportedStudent represents one row parsed from a CSV or Excel student roster.
type ImportedStudent struct {
	NIS      string
	FullName string
}

// ParseStudentsFromExcel reads student rows from an uploaded .xlsx file.
// Expected columns: NIS (optional) and Nama/Full Name, or single column Nama.
// If the first row looks like a header (contains "nama" or "nis"), it is skipped.
func (s *ExcelService) ParseStudentsFromExcel(r io.Reader) ([]ImportedStudent, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("open excel: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	if sheet == "" {
		return nil, fmt.Errorf("workbook has no sheets")
	}

	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}
	return normalizeImportedRows(rows), nil
}

// ParseStudentsFromCSV reads student rows from an uploaded .csv file.
func (s *ExcelService) ParseStudentsFromCSV(r io.Reader) ([]ImportedStudent, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}
	return normalizeImportedRows(rows), nil
}

func normalizeImportedRows(rows [][]string) []ImportedStudent {
	var result []ImportedStudent
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}

		var col0, col1 string
		col0 = strings.TrimSpace(row[0])
		if len(row) > 1 {
			col1 = strings.TrimSpace(row[1])
		}

		// Skip header row if detected
		if i == 0 {
			l0 := strings.ToLower(col0)
			l1 := strings.ToLower(col1)
			if strings.Contains(l0, "nama") || strings.Contains(l0, "nis") ||
				l0 == "no" || l0 == "no." || l0 == "nomor" ||
				strings.Contains(l1, "nama") {
				continue
			}
		}

		var nis, fullName string
		if col1 != "" {
			// Two+ columns: assume Col A = NIS (or No), Col B = FullName
			nis = col0
			fullName = col1
		} else {
			fullName = col0
		}

		fullName = strings.TrimSpace(fullName)
		if fullName == "" {
			continue
		}

		result = append(result, ImportedStudent{
			NIS:      nis,
			FullName: fullName,
		})
	}
	return result
}

// ParsedAnswerRow represents one student's answer row extracted from the uploaded exam Excel.
type ParsedAnswerRow struct {
	RowNumber  int
	Name       string
	ClassName  string
	RawAnswers string
}

// ParsedExamSheet holds the answer key and student answer rows from an uploaded .xlsx file.
type ParsedExamSheet struct {
	AnswerKey string
	Rows      []ParsedAnswerRow
}

// ParseExamAnswers reads an uploaded .xlsx file following the PRD format:
// B1 = Answer Key
// Row 4+ = No (A), Nama (B), Kelas (C), Jawaban (D)
func (s *ExcelService) ParseExamAnswers(r io.Reader) (*ParsedExamSheet, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("open excel: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	if sheet == "" {
		return nil, fmt.Errorf("workbook has no sheets")
	}

	b1, err := f.GetCellValue(sheet, "B1")
	if err != nil {
		return nil, fmt.Errorf("read answer key cell B1: %w", err)
	}
	answerKey := strings.ToUpper(strings.TrimSpace(b1))
	if answerKey == "" {
		return nil, fmt.Errorf("answer key in cell B1 is empty")
	}

	allRows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}

	var parsedRows []ParsedAnswerRow
	// Row 1 = index 0 (JAWABAN), Row 2 = index 1 (blank), Row 3 = index 2 (headers), Row 4+ = index 3+
	for idx := 3; idx < len(allRows); idx++ {
		row := allRows[idx]
		var name, className, rawAns string
		if len(row) > 1 {
			name = strings.TrimSpace(row[1])
		}
		if len(row) > 2 {
			className = strings.TrimSpace(row[2])
		}
		if len(row) > 3 {
			rawAns = strings.ToUpper(strings.TrimSpace(row[3]))
		}

		// Skip completely empty trailing rows
		if name == "" && rawAns == "" {
			continue
		}
		if name == "" {
			continue
		}

		parsedRows = append(parsedRows, ParsedAnswerRow{
			RowNumber:  idx + 1,
			Name:       name,
			ClassName:  className,
			RawAnswers: rawAns,
		})
	}

	if len(parsedRows) == 0 {
		return nil, fmt.Errorf("no student answer rows found starting at row 4")
	}

	return &ParsedExamSheet{
		AnswerKey: answerKey,
		Rows:      parsedRows,
	}, nil
}

// ExportStudentRow represents one student's row in the exported Excel report.
type ExportStudentRow struct {
	NIS          string
	FullName     string
	CorrectCount int
	WrongCount   int
	PGScore      float64
	EssayScore   float64
	FinalScore   float64
	IsPassed     bool
}

// ExportExamReport generates a 2-sheet .xlsx report ("Rekap Nilai" and "Analisis Butir Soal").
func (s *ExcelService) ExportExamReport(
	exam models.Exam,
	className string,
	teacherName string,
	rows []ExportStudentRow,
	items []models.ItemAnalysis,
) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheetRekap = "Rekap Nilai"
	const sheetItems = "Analisis Butir Soal"

	defaultSheet := f.GetSheetName(0)
	if err := f.SetSheetName(defaultSheet, sheetRekap); err != nil {
		return nil, fmt.Errorf("rename sheet: %w", err)
	}
	if _, err := f.NewSheet(sheetItems); err != nil {
		return nil, fmt.Errorf("create item analysis sheet: %w", err)
	}

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#1E293B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 13, Color: "#0F172A"},
	})

	// Sheet 1: Rekap Nilai
	_ = f.SetCellValue(sheetRekap, "A1", fmt.Sprintf("Laporan Hasil Ujian: %s", exam.Title))
	_ = f.SetCellStyle(sheetRekap, "A1", "A1", titleStyle)
	_ = f.SetCellValue(sheetRekap, "A2", fmt.Sprintf("Mata Pelajaran: %s | Kelas: %s | Guru: %s", exam.Subject, className, teacherName))
	_ = f.SetCellValue(sheetRekap, "A3", fmt.Sprintf("KKM: %.1f | Bobot PG: %.0f%% | Bobot Esai: %.0f%% | Reliabilitas KR-20: %.4f (%s)",
		exam.KKM, exam.PGWeight, exam.EssayWeight, exam.ReliabilityScore, InterpretReliability(exam.ReliabilityScore)))

	rekapHeaders := []string{"No", "NIS", "Nama Siswa", "Benar", "Salah", "Skor PG", "Nilai Esai", "Nilai Akhir", "Status"}
	for idx, h := range rekapHeaders {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 5)
		_ = f.SetCellValue(sheetRekap, cell, h)
		_ = f.SetCellStyle(sheetRekap, cell, cell, headerStyle)
	}

	for i, r := range rows {
		rowNum := i + 6
		status := "REMEDIAL"
		if r.IsPassed {
			status = "TUNTAS"
		}
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("A%d", rowNum), i+1)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("B%d", rowNum), r.NIS)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("C%d", rowNum), r.FullName)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("D%d", rowNum), r.CorrectCount)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("E%d", rowNum), r.WrongCount)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("F%d", rowNum), r.PGScore)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("G%d", rowNum), r.EssayScore)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("H%d", rowNum), r.FinalScore)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("I%d", rowNum), status)
	}

	if len(rows) > 0 {
		var sumFinal, minFinal, maxFinal float64
		passed := 0
		for i, r := range rows {
			sumFinal += r.FinalScore
			if i == 0 || r.FinalScore < minFinal {
				minFinal = r.FinalScore
			}
			if i == 0 || r.FinalScore > maxFinal {
				maxFinal = r.FinalScore
			}
			if r.IsPassed {
				passed++
			}
		}
		avgFinal := sumFinal / float64(len(rows))
		passPct := (float64(passed) / float64(len(rows))) * 100.0
		summaryRow := len(rows) + 7
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("C%d", summaryRow), "RINGKASAN KELAS")
		_ = f.SetCellStyle(sheetRekap, fmt.Sprintf("C%d", summaryRow), fmt.Sprintf("C%d", summaryRow), titleStyle)
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("F%d", summaryRow), fmt.Sprintf("Min: %.2f", minFinal))
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("G%d", summaryRow), fmt.Sprintf("Max: %.2f", maxFinal))
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("H%d", summaryRow), fmt.Sprintf("Rata-rata: %.2f", avgFinal))
		_ = f.SetCellValue(sheetRekap, fmt.Sprintf("I%d", summaryRow), fmt.Sprintf("Tuntas: %d/%d (%.1f%%)", passed, len(rows), passPct))
	}

	_ = f.SetColWidth(sheetRekap, "A", "A", 6)
	_ = f.SetColWidth(sheetRekap, "B", "B", 14)
	_ = f.SetColWidth(sheetRekap, "C", "C", 32)
	_ = f.SetColWidth(sheetRekap, "D", "I", 13)

	// Sheet 2: Analisis Butir Soal
	_ = f.SetCellValue(sheetItems, "A1", fmt.Sprintf("Analisis Butir Soal: %s (%s)", exam.Title, className))
	_ = f.SetCellStyle(sheetItems, "A1", "A1", titleStyle)

	itemHeaders := []string{"No Soal", "Kunci", "Kesukaran (P)", "Kategori P", "Daya Pembeda (D)", "Kategori D", "Distribusi Pengecoh", "Status"}
	for idx, h := range itemHeaders {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 3)
		_ = f.SetCellValue(sheetItems, cell, h)
		_ = f.SetCellStyle(sheetItems, cell, cell, headerStyle)
	}

	for i, it := range items {
		rowNum := i + 4
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("A%d", rowNum), it.QuestionNumber)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("B%d", rowNum), it.CorrectKey)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("C%d", rowNum), it.DifficultyIndex)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("D%d", rowNum), it.DifficultyCategory)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("E%d", rowNum), it.DiscriminationIndex)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("F%d", rowNum), it.DiscriminationCategory)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("G%d", rowNum), it.DistractorStats)
		_ = f.SetCellValue(sheetItems, fmt.Sprintf("H%d", rowNum), it.StatusFlag)
	}

	_ = f.SetColWidth(sheetItems, "A", "B", 10)
	_ = f.SetColWidth(sheetItems, "C", "F", 18)
	_ = f.SetColWidth(sheetItems, "G", "G", 44)
	_ = f.SetColWidth(sheetItems, "H", "H", 12)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write report workbook: %w", err)
	}
	return buf.Bytes(), nil
}
