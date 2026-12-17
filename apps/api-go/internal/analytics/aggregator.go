// ============================================================
// File      : aggregator.go
// Proyek    : ContentHub
// Deskripsi : Diagnostik Sentiment-to-Retention Gap & Micro-Retention berbasis bukti
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package analytics

// SentimentGapInput menggabungkan metrik retensi video dengan proporsi komentar negatif.
type SentimentGapInput struct {
	MasterContentID        string
	Title                  string
	Views                  int64
	Retention3sPct         float64
	NegativeSentimentRatio float64
}

// SentimentGapDiagnostic memberikan flag audit apabila hook kuat namun sentimen penonton negatif.
type SentimentGapDiagnostic struct {
	MasterContentID        string
	Title                  string
	Views                  int64
	NegativeSentimentRatio float64
	IsMisalignedHook       bool
	DiagnosticFlag         string
}

const (
	highInitialRetentionThresholdPct = 65.0
	highNegativeSentimentRatio       = 0.30
	minStatisticalViews              = 500
)

// EvaluateSentimentGap mendeteksi konten yang berisiko clickbait atau analogi membingungkan.
func EvaluateSentimentGap(input SentimentGapInput) SentimentGapDiagnostic {
	isMisaligned := input.Views >= minStatisticalViews &&
		input.Retention3sPct >= highInitialRetentionThresholdPct &&
		input.NegativeSentimentRatio >= highNegativeSentimentRatio

	flag := "aligned"
	if isMisaligned {
		flag = "misaligned_hook_or_unclear_analogy"
	}

	return SentimentGapDiagnostic{
		MasterContentID:        input.MasterContentID,
		Title:                  input.Title,
		Views:                  input.Views,
		NegativeSentimentRatio: input.NegativeSentimentRatio,
		IsMisalignedHook:       isMisaligned,
		DiagnosticFlag:         flag,
	}
}
