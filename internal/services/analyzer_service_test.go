package services

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAnalyze_ScoringItemAnalysisAndKR20(t *testing.T) {
	svc := NewAnalyzerService()
	key := "ABCDE"

	submissions := []StudentSubmission{
		{StudentID: 1, FullName: "Siswa 1", RawAnswers: "ABCDE"}, // 5/5 = 100
		{StudentID: 2, FullName: "Siswa 2", RawAnswers: "ABCDA"}, // 4/5 = 80
		{StudentID: 3, FullName: "Siswa 3", RawAnswers: "ABCAE"}, // 4/5 = 80
		{StudentID: 4, FullName: "Siswa 4", RawAnswers: "AACCC"}, // 1/5 = 20
		{StudentID: 5, FullName: "Siswa 5", RawAnswers: "BBCDE"}, // 4/5 = 80
		{StudentID: 6, FullName: "Siswa 6", RawAnswers: "XXXXX"}, // 0/5 = 0
		{StudentID: 7, FullName: "Siswa 7", RawAnswers: "ABBCE"}, // 3/5 = 60
		{StudentID: 8, FullName: "Siswa 8", RawAnswers: "AB"},    // short answer -> padded "AB---" = 2/5 = 40
	}

	out, err := svc.Analyze(key, submissions, 70, 75)
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}

	if out.TotalQuestions != 5 {
		t.Fatalf("expected 5 questions, got %d", out.TotalQuestions)
	}
	if len(out.Warnings) != 1 {
		t.Fatalf("expected 1 length warning for Siswa 8, got %d (%v)", len(out.Warnings), out.Warnings)
	}

	// Check Siswa 1: PGScore=100, FinalScore=70 (70% weight, 0 essay), IsPassed=false (<75)
	r0 := out.Results[0]
	if r0.CorrectCount != 5 || r0.PGScore != 100 || r0.FinalScore != 70 || r0.IsPassed {
		t.Fatalf("unexpected result for Siswa 1: %+v", r0)
	}

	// Check Siswa 8 padded answer
	r7 := out.Results[7]
	if r7.RawAnswers != "AB---" || r7.CorrectCount != 2 || r7.PGScore != 40 {
		t.Fatalf("unexpected result for Siswa 8: %+v", r7)
	}

	// Question 1 (key A): Siswa 1,2,3,4,7,8 answered A => 6/8 = 0.75 (Mudah)
	item1 := out.ItemAnalyses[0]
	if math.Abs(item1.DifficultyIndex-0.75) > 0.0001 {
		t.Fatalf("expected Q1 P=0.75, got %v", item1.DifficultyIndex)
	}
	if item1.DifficultyCategory != "Mudah" {
		t.Fatalf("expected Q1 Mudah, got %q", item1.DifficultyCategory)
	}

	// Verify distractor JSON parses cleanly
	var dist map[string]int
	if err := json.Unmarshal([]byte(item1.DistractorStats), &dist); err != nil {
		t.Fatalf("invalid distractor JSON: %v", err)
	}
	if dist["A"] != 6 || dist["B"] != 1 || dist["X"] != 1 {
		t.Fatalf("unexpected Q1 distractors: %+v", dist)
	}

	// KR-20 should be a finite value <= 1.0
	if math.IsNaN(out.ReliabilityScore) || out.ReliabilityScore > 1.0 {
		t.Fatalf("unexpected KR-20 score: %v", out.ReliabilityScore)
	}
}

func TestAnalyze_RuneSafeTruncation(t *testing.T) {
	svc := NewAnalyzerService()
	out, err := svc.Analyze("ABC", []StudentSubmission{
		{StudentID: 1, FullName: "Test", RawAnswers: "AB✓DE"},
	}, 100, 75)
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}
	if out.Results[0].RawAnswers != "AB✓" || out.Results[0].CorrectCount != 2 {
		t.Fatalf("unexpected rune-safe truncation result: %+v", out.Results[0])
	}
}
