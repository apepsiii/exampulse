package services

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"exampulse/internal/models"
)

// StudentSubmission is the matched input for one student's PG answers.
type StudentSubmission struct {
	StudentID  int64
	FullName   string
	RawAnswers string
}

// AnalysisOutput holds the full grading and item analysis output ready to persist.
type AnalysisOutput struct {
	AnswerKey        string
	TotalQuestions   int
	ReliabilityScore float64
	Results          []models.ExamResult
	ItemAnalyses     []models.ItemAnalysis
	Warnings         []string
}

// AnalyzerService computes PG scores, item difficulty (P), discrimination (D),
// distractor distributions, and KR-20 reliability.
type AnalyzerService struct{}

// NewAnalyzerService creates a new AnalyzerService.
func NewAnalyzerService() *AnalyzerService {
	return &AnalyzerService{}
}

// Analyze grades all student submissions against answerKey and computes classical item analysis.
func (s *AnalyzerService) Analyze(
	answerKey string,
	submissions []StudentSubmission,
	pgWeight float64,
	kkm float64,
) (*AnalysisOutput, error) {
	key := strings.ToUpper(strings.TrimSpace(answerKey))
	keyRunes := []rune(key)
	n := len(keyRunes)
	if n == 0 {
		return nil, fmt.Errorf("answer key cannot be empty")
	}
	if len(submissions) == 0 {
		return nil, fmt.Errorf("at least one student submission is required")
	}

	warnings := make([]string, 0)
	results := make([]models.ExamResult, len(submissions))
	resultRunes := make([][]rune, len(submissions))

	// Step 1: Normalize answers and compute per-student PG scores
	for idx, sub := range submissions {
		normAns, ansRunes, changed, msg := normalizeStudentAnswer(sub.RawAnswers, n)
		if changed {
			warnings = append(warnings, fmt.Sprintf("%s: %s", sub.FullName, msg))
		}
		resultRunes[idx] = ansRunes

		correct := 0
		for q := 0; q < n; q++ {
			if ansRunes[q] == keyRunes[q] {
				correct++
			}
		}
		wrong := n - correct
		pgScore := round2((float64(correct) / float64(n)) * 100.0)
		finalScore := round2(pgScore * (pgWeight / 100.0))

		results[idx] = models.ExamResult{
			StudentID:    sub.StudentID,
			RawAnswers:   normAns,
			CorrectCount: correct,
			WrongCount:   wrong,
			PGScore:      pgScore,
			EssayScore:   0,
			FinalScore:   finalScore,
			IsPassed:     finalScore >= kkm,
		}
	}

	// Step 2: Sort indices descending by CorrectCount for 27% upper/lower discrimination groups
	sortedIdx := make([]int, len(results))
	for i := range results {
		sortedIdx[i] = i
	}
	sort.SliceStable(sortedIdx, func(a, b int) bool {
		return results[sortedIdx[a]].CorrectCount > results[sortedIdx[b]].CorrectCount
	})

	totalStudents := len(results)
	groupSize := int(math.Round(0.27 * float64(totalStudents)))
	if totalStudents >= 2 && groupSize < 1 {
		groupSize = 1
	}

	// Step 3: Per-item analysis (P, D, Distractors, StatusFlag) & KR-20 sum(p*q)
	itemAnalyses := make([]models.ItemAnalysis, n)
	sumPQ := 0.0

	for q := 0; q < n; q++ {
		targetKey := keyRunes[q]
		correctTotal := 0

		distractors := map[string]int{
			"A":     0,
			"B":     0,
			"C":     0,
			"D":     0,
			"E":     0,
			"EMPTY": 0,
		}

		for idx := range results {
			ch := resultRunes[idx][q]
			if ch == targetKey {
				correctTotal++
			}
			switch ch {
			case 'A', 'B', 'C', 'D', 'E':
				distractors[string(ch)]++
			case '-', ' ':
				distractors["EMPTY"]++
			default:
				distractors[string(ch)]++
			}
		}

		p := float64(correctTotal) / float64(totalStudents)
		qProp := 1.0 - p
		sumPQ += p * qProp

		var d float64
		if totalStudents >= 2 && groupSize > 0 {
			upperCorrect := 0
			for i := 0; i < groupSize; i++ {
				if resultRunes[sortedIdx[i]][q] == targetKey {
					upperCorrect++
				}
			}
			lowerCorrect := 0
			for i := totalStudents - groupSize; i < totalStudents; i++ {
				if resultRunes[sortedIdx[i]][q] == targetKey {
					lowerCorrect++
				}
			}
			d = (float64(upperCorrect) / float64(groupSize)) - (float64(lowerCorrect) / float64(groupSize))
		}

		pRounded := round4(p)
		dRounded := round4(d)
		diffCat := categorizeDifficulty(pRounded)
		discCat := categorizeDiscrimination(dRounded)
		statusFlag := determineStatusFlag(pRounded, dRounded)

		distJSON, _ := json.Marshal(distractors)

		itemAnalyses[q] = models.ItemAnalysis{
			QuestionNumber:         q + 1,
			CorrectKey:             string(targetKey),
			DifficultyIndex:        pRounded,
			DifficultyCategory:     diffCat,
			DiscriminationIndex:    dRounded,
			DiscriminationCategory: discCat,
			DistractorStats:        string(distJSON),
			StatusFlag:             statusFlag,
		}
	}

	// Step 4: KR-20 Reliability
	reliability := computeKR20(n, results, sumPQ)

	return &AnalysisOutput{
		AnswerKey:        key,
		TotalQuestions:   n,
		ReliabilityScore: round4(reliability),
		Results:          results,
		ItemAnalyses:     itemAnalyses,
		Warnings:         warnings,
	}, nil
}

func normalizeStudentAnswer(raw string, expectedLen int) (string, []rune, bool, string) {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	// Replace internal spaces with '-' so empty positions remain visible
	cleaned = strings.ReplaceAll(cleaned, " ", "-")

	runes := []rune(cleaned)
	origLen := len(runes)
	if origLen == expectedLen {
		return cleaned, runes, false, ""
	}
	if origLen < expectedLen {
		padded := cleaned + strings.Repeat("-", expectedLen-origLen)
		return padded, []rune(padded), true, fmt.Sprintf("panjang jawaban (%d) kurang dari kunci (%d); sisa soal ditandai kosong/salah", origLen, expectedLen)
	}
	truncatedRunes := runes[:expectedLen]
	return string(truncatedRunes), truncatedRunes, true, fmt.Sprintf("panjang jawaban (%d) melebihi kunci (%d); kelebihan karakter diabaikan", origLen, expectedLen)
}

func categorizeDifficulty(p float64) string {
	switch {
	case p < 0.30:
		return "Sukar"
	case p <= 0.70:
		return "Sedang"
	default:
		return "Mudah"
	}
}

func categorizeDiscrimination(d float64) string {
	switch {
	case d >= 0.40:
		return "Sangat Baik"
	case d >= 0.30:
		return "Baik"
	case d >= 0.20:
		return "Cukup"
	default:
		return "Jelek"
	}
}

func determineStatusFlag(p, d float64) string {
	if d < 0 || p == 0 {
		return "ANULIR"
	}
	if d < 0.20 || p < 0.15 || p > 0.90 {
		return "REVISI"
	}
	return "VALID"
}

func computeKR20(k int, results []models.ExamResult, sumPQ float64) float64 {
	nStudents := len(results)
	if k <= 1 || nStudents <= 1 {
		return 0
	}

	mean := 0.0
	for _, r := range results {
		mean += float64(r.CorrectCount)
	}
	mean /= float64(nStudents)

	variance := 0.0
	for _, r := range results {
		diff := float64(r.CorrectCount) - mean
		variance += diff * diff
	}
	variance /= float64(nStudents)

	if variance <= 0 {
		return 0
	}

	kr20 := (float64(k) / float64(k-1)) * ((variance - sumPQ) / variance)
	return kr20
}

// InterpretReliability returns a human-readable Indonesian label for KR-20.
func InterpretReliability(r float64) string {
	switch {
	case r >= 0.80:
		return "Sangat Tinggi"
	case r >= 0.60:
		return "Tinggi"
	case r >= 0.40:
		return "Cukup"
	case r >= 0.20:
		return "Rendah"
	default:
		return "Sangat Rendah"
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
