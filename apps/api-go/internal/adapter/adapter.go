// ============================================================
// File      : adapter.go
// Proyek    : ContentHub
// Deskripsi : Kontrak ortogonal SocialPlatformAdapter untuk multi-platform publishing & analitik
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package adapter

import (
	"context"
	"time"
)

// PlatformIdentifier merepresentasikan nama kanonik platform sosial media.
type PlatformIdentifier string

const (
	PlatformYouTube   PlatformIdentifier = "youtube"
	PlatformInstagram PlatformIdentifier = "instagram"
	PlatformTikTok    PlatformIdentifier = "tiktok"
)

// PublishPayload menyatukan data publikasi lintas platform tanpa membocorkan detail SDK.
type PublishPayload struct {
	VariantID     string
	VideoStreamID string
	Caption       string
	Hashtags      []string
	ScheduledAt   *time.Time
}

// PublishReceipt memuat hasil publikasi eksternal yang dikembalikan oleh platform.
type PublishReceipt struct {
	ExternalPostID  string
	ExternalPostURL string
	PublishedAt     time.Time
}

// RetentionMetrics memuat metrik diagnostik Micro-Retention (0.00 - 100.00).
type RetentionMetrics struct {
	Views             int64
	Likes             int64
	CommentsCount     int64
	Shares            int64
	Saves             int64
	Retention1sPct    float64
	Retention3sPct    float64
	RetentionMidPct   float64
	CompletionRatePct float64
	AvgWatchTimeSec   float64
}

// SocialPlatformAdapter mendefinisikan deep module interface (Ousterhout) sehingga
// penambahan platform baru tidak memengaruhi scheduler maupun worker inti.
type SocialPlatformAdapter interface {
	Platform() PlatformIdentifier
	PublishVideo(ctx context.Context, accessToken string, payload PublishPayload) (PublishReceipt, error)
	FetchRetentionMetrics(ctx context.Context, accessToken string, externalPostID string) (RetentionMetrics, error)
}
