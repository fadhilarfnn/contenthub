// ============================================================
// File      : models.go
// Proyek    : ContentHub (apps/api-go/internal/library)
// Deskripsi : Model domain & validasi input murni untuk Series, MasterContent, dan Audit DSL
// ============================================================

package library

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

// DefaultWorkspaceID adalah UUID deterministik workspace lokal tunggal default ContentHub.
const DefaultWorkspaceID = "00000000-0000-0000-0000-000000000001"

var (
	ErrNotFound      = errors.New("Naskah konten tidak ditemukan")
	ErrInvalidInput  = errors.New("invalid input")
	ErrConflict                  = errors.New("Naskah ini sudah diubah orang lain")
	ErrAssetConflict             = errors.New("File Google Drive ini sudah ditautkan ke naskah konten lain.")
	ErrPublicationNotFound       = errors.New("Publikasi tidak ditemukan.")
	ErrPublicationActiveConflict = errors.New("Publikasi untuk video ini di platform tersebut sedang diproses.")
	ErrContentNotReadyToPublish  = errors.New("Naskah belum berstatus siap_unggah. Pastikan validasi terakhir lolos dan video Drive sudah tertaut.")
	ErrAssetNotFound              = errors.New("Aset video tidak ditemukan pada naskah ini.")
	ErrAssetNotVideo              = errors.New("Hanya aset bertipe video/* yang dapat diunggah ke Instagram.")
	ErrSocialAccountNotFound      = errors.New("Akun sosial media tidak ditemukan.")
	ErrSocialAccountAlreadyExists = errors.New("Akun sosial media dengan platform dan ID tersebut sudah terdaftar.")
	ErrSocialAccountDisabled      = errors.New("Akun sosial media sedang dinonaktifkan atau tokennya sudah dihapus.")
	uuidPattern                  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	allowedTypes                 = map[string]bool{"education": true, "general": true, "viral": true}
	allowedPlatforms             = map[string]bool{"tiktok": true, "youtube_shorts": true, "instagram_reels": true}
	allowedPublicationPlatforms  = map[string]bool{"instagram": true}
	allowedAssetRoles = map[string]bool{
		"script_md":      true,
		"raw_video":      true,
		"final_vertical": true,
		"thumbnail":      true,
	}
	allowedStatuses = map[string]bool{
		"idea":              true,
		"drafting_dsl":      true,
		"validation_passed": true,
		"production":        true,
		"ui_check":          true,
		"scheduled":         true,
		"published":         true,
		"analyzed":          true,
		"failed":            true,
	}
)

type Store interface {
	Ping(ctx context.Context) error
	ListSeries(ctx context.Context, workspaceID string) ([]Series, error)
	CreateSeries(ctx context.Context, input CreateSeriesInput) (Series, error)
	ListContents(ctx context.Context, workspaceID string, seriesID string, status string) ([]MasterContent, error)
	GetContent(ctx context.Context, id string) (MasterContent, error)
	CreateContent(ctx context.Context, input CreateContentInput) (MasterContent, error)
	UpdateContent(ctx context.Context, id string, input UpdateContentInput) (MasterContent, error)
	SaveValidationRun(ctx context.Context, contentID string, input SaveValidationInput, expectedVersion int) (ValidationRunResult, error)
	ListValidationRuns(ctx context.Context, contentID string) ([]ValidationRunResult, error)
	ListContentAssets(ctx context.Context, contentID string) ([]DriveAsset, error)
	LinkContentAsset(ctx context.Context, contentID string, input LinkDriveAssetInput, expectedVersion int) (LinkedDriveAssetResponse, error)
	GetDashboardSummary(ctx context.Context, workspaceID string) (DashboardSummary, error)
	ListSocialAccounts(ctx context.Context) ([]SocialAccount, error)
	CreateSocialAccount(ctx context.Context, input CreateSocialAccountInput) (SocialAccount, error)
	DisableSocialAccount(ctx context.Context, id string) (SocialAccount, error)
	CreatePublication(ctx context.Context, contentID string, input CreatePublicationInput) (QueuedPublicationContext, error)
	GetPublication(ctx context.Context, id string) (Publication, error)
	UpdatePublicationStatus(ctx context.Context, id string, input UpdatePublicationStatusInput) error
}

const (
	SocialAccountStatusActive   = "active"
	SocialAccountStatusDisabled = "disabled"
)

type SocialAccount struct {
	ID                string    `json:"id"`
	Platform          string    `json:"platform"`
	ExternalAccountID string    `json:"external_account_id"`
	DisplayName       string    `json:"display_name"`
	Status            string    `json:"status"`
	Warning           *string   `json:"warning,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type CreateSocialAccountInput struct {
	Platform          string
	ExternalAccountID string
	DisplayName       string
	TokenCiphertext   []byte
	TokenNonce        []byte
}

const (
	PublicationStatusQueued     = "queued"
	PublicationStatusProcessing = "processing"
	PublicationStatusPublished  = "published"
	PublicationStatusFailed     = "failed"

	StalePublicationThreshold       = 15 * time.Minute
	PublicationErrorCodeInterrupted = "INTERRUPTED"
	PublicationErrorMsgInterrupted  = "Proses terhenti sebelum selesai. Cek Instagram sebelum mengunggah ulang."
)

type Publication struct {
	ID              string    `json:"id"`
	MasterContentID string    `json:"master_content_id"`
	DriveAssetID    string    `json:"drive_asset_id"`
	SocialAccountID *string   `json:"social_account_id"`
	Platform        string    `json:"platform"`
	Status          string    `json:"status"`
	ContainerID     *string   `json:"container_id"`
	MediaID         *string   `json:"media_id"`
	ErrorCode       *string   `json:"error_code"`
	ErrorMessage    *string   `json:"error_message"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CreatePublicationInput struct {
	Platform  string
	AssetID   string
	AccountID string
	Caption   string
}

type UpdatePublicationStatusInput struct {
	Status       string
	ContainerID  *string
	MediaID      *string
	ErrorCode    *string
	ErrorMessage *string
}

type QueuedPublicationContext struct {
	Publication       Publication
	DriveFileID       string
	FileSizeBytes     *int64
	MimeType          string
	ExternalAccountID string
	TokenCiphertext   []byte
	TokenNonce        []byte
}

const (
	StatusDraft          = "draft"
	StatusPerluPerbaikan = "perlu_perbaikan"
	StatusTervalidasi    = "tervalidasi"
	StatusSiapUnggah     = "siap_unggah"
)

type DashboardStatusCounts struct {
	Draft          int `json:"draft"`
	PerluPerbaikan int `json:"perlu_perbaikan"`
	Tervalidasi    int `json:"tervalidasi"`
	SiapUnggah     int `json:"siap_unggah"`
}

type DashboardSeriesSummary struct {
	SeriesID      *string               `json:"series_id"`
	SeriesName    string                `json:"series_name"`
	TotalContents int                   `json:"total_contents"`
	StatusCounts  DashboardStatusCounts `json:"status_counts"`
}

type DashboardRecentContent struct {
	ID                    string    `json:"id"`
	Title                 string    `json:"title"`
	SeriesID              *string   `json:"series_id"`
	SeriesName            *string   `json:"series_name"`
	ContentType           string    `json:"content_type"`
	DerivedStatus         string    `json:"derived_status"`
	LatestValidationScore *int      `json:"latest_validation_score"`
	VideoAssetCount       int       `json:"video_asset_count"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type DashboardSummary struct {
	WorkspaceID            string                   `json:"workspace_id"`
	TotalContents          int                      `json:"total_contents"`
	StatusCounts           DashboardStatusCounts    `json:"status_counts"`
	ActiveValidatedCount   int                      `json:"active_validated_count"`
	AverageValidationScore *float64                 `json:"average_validation_score"`
	BySeries               []DashboardSeriesSummary `json:"by_series"`
	RecentContents         []DashboardRecentContent `json:"recent_contents"`
}

// DeriveContentProgressStatus menurunkan status progres konten dari validasi aktif
// dan jumlah aset video Drive (lihat docs/dashboard-progress-status.md).
func DeriveContentProgressStatus(hasActiveValidation bool, activePassed bool, videoAssetCount int) string {
	if !hasActiveValidation {
		return StatusDraft
	}
	if !activePassed {
		return StatusPerluPerbaikan
	}
	if videoAssetCount >= 1 {
		return StatusSiapUnggah
	}
	return StatusTervalidasi
}

type DriveAsset struct {
	ID              string    `json:"id"`
	MasterContentID string    `json:"master_content_id"`
	DriveFileID     string    `json:"drive_file_id"`
	FileName        string    `json:"file_name"`
	AssetRole       string    `json:"asset_role"`
	MimeType        string    `json:"mime_type"`
	FileSizeBytes   *int64    `json:"file_size_bytes"`
	ThumbnailURL    *string   `json:"thumbnail_url"`
	LastSyncedAt    time.Time `json:"last_synced_at"`
}

type LinkedDriveAssetResponse struct {
	DriveAsset
	ContentVersion int `json:"content_version"`
}

type LinkDriveAssetInput struct {
	DriveFileID   string
	FileName      string
	AssetRole     string
	MimeType      string
	FileSizeBytes *int64
	ThumbnailURL  *string
	ChecksumMD5   *string
}

type Series struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description,omitempty"`
	DriveFolderID *string   `json:"drive_folder_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type CreateSeriesInput struct {
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type MasterContent struct {
	ID                     string    `json:"id"`
	WorkspaceID            string    `json:"workspace_id"`
	SeriesID               *string   `json:"series_id"`
	SeriesName             *string   `json:"series_name,omitempty"`
	ParentContentID        *string   `json:"parent_content_id"`
	Title                  string    `json:"title"`
	ContentType            string    `json:"content_type"`
	HookType               *string   `json:"hook_type"`
	ScriptDSL              string    `json:"script_dsl"`
	Status                 string    `json:"status"`
	Version                int       `json:"version"`
	DriveFolderID          *string   `json:"drive_folder_id"`
	LatestValidationScore  *int      `json:"latest_validation_score"`
	LatestValidationPassed *bool     `json:"latest_validation_passed"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type CreateContentInput struct {
	WorkspaceID     string  `json:"workspace_id"`
	SeriesID        *string `json:"series_id"`
	ParentContentID *string `json:"parent_content_id"`
	Title           string  `json:"title"`
	ContentType     string  `json:"content_type"`
	HookType        *string `json:"hook_type"`
	ScriptDSL       string  `json:"script_dsl"`
}

type UpdateContentInput struct {
	Version     int     `json:"version"`
	HasSeriesID bool    `json:"-"`
	SeriesID    *string `json:"series_id"`
	Title       *string `json:"title"`
	ContentType *string `json:"content_type"`
	HasHookType bool    `json:"-"`
	HookType    *string `json:"hook_type"`
	ScriptDSL   *string `json:"script_dsl"`
	Status      *string `json:"status"`
}

type ValidateContentInput struct {
	DefaultPlatform string `json:"default_platform"`
	Version         *int   `json:"version,omitempty"`
}

type SaveValidationInput struct {
	RulesetVersion     string
	Score              int
	Passed             bool
	HardFailureCount   int
	GuidelineCount     int
	EvaluatedRuleCount int
	ParseDiagnostics   []ParseDiagnostic
	Issues             []ValidationIssue
}

type ParseDiagnostic struct {
	Code       string `json:"code"`
	LineNumber int    `json:"line_number"`
	Message    string `json:"message"`
}

type ValidationIssue struct {
	RuleID             string  `json:"rule_id"`
	RuleName           string  `json:"rule_name,omitempty"`
	Severity           string  `json:"severity"`
	VerificationStatus string  `json:"verification_status"`
	LineStart          *int    `json:"line_start"`
	LineEnd            *int    `json:"line_end"`
	Message            string  `json:"message"`
	MeasuredDetail     *string `json:"measured_detail,omitempty"`
	Citation           string  `json:"citation"`
	ReferencePath      string  `json:"reference_path"`
}

type ValidationRunResult struct {
	ID                 string            `json:"id"`
	MasterContentID    string            `json:"master_content_id"`
	ValidatorType      string            `json:"validator_type"`
	RulesetVersion     string            `json:"ruleset_version"`
	Score              int               `json:"score"`
	Passed             bool              `json:"passed"`
	HardFailureCount   int               `json:"hard_failure_count"`
	GuidelineCount     int               `json:"guideline_count"`
	EvaluatedRuleCount int               `json:"evaluated_rule_count,omitempty"`
	ParseDiagnostics   []ParseDiagnostic `json:"parse_diagnostics,omitempty"`
	Issues             []ValidationIssue `json:"issues"`
	CreatedAt          time.Time         `json:"created_at"`
}

func IsValidUUID(value string) bool {
	return uuidPattern.MatchString(strings.TrimSpace(value))
}

func ResolveWorkspaceID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultWorkspaceID, nil
	}
	if !IsValidUUID(trimmed) {
		return "", fmtInvalidInput("workspace_id harus berformat UUID yang valid")
	}
	return trimmed, nil
}

func ValidateContentType(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "education", nil
	}
	if !allowedTypes[normalized] {
		return "", fmtInvalidInput("content_type harus education, general, atau viral")
	}
	return normalized, nil
}

func ValidateStatus(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if !allowedStatuses[normalized] {
		return "", fmtInvalidInput("status konten tidak valid")
	}
	return normalized, nil
}

func ValidatePlatform(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "tiktok", nil
	}
	if !allowedPlatforms[normalized] {
		return "", fmtInvalidInput("default_platform harus tiktok, youtube_shorts, atau instagram_reels")
	}
	return normalized, nil
}

func ValidateVersionNumber(version int) error {
	if version < 1 || version > 2_147_483_647 {
		return fmtInvalidInput("version wajib berupa bilangan bulat >= 1")
	}
	return nil
}

func ValidateAssetRole(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "raw_video", nil
	}
	if !allowedAssetRoles[normalized] {
		return "", fmtInvalidInput("asset_role harus script_md, raw_video, final_vertical, atau thumbnail")
	}
	return normalized, nil
}

func ValidatePublicationPlatform(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if !allowedPublicationPlatforms[normalized] {
		return "", fmtInvalidInput("platform harus instagram")
	}
	return normalized, nil
}

func fmtInvalidInput(msg string) error {
	return errors.Join(ErrInvalidInput, errors.New(msg))
}
