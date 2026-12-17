// ============================================================
// File      : cache.go
// Proyek    : ContentHub
// Deskripsi : Kontrak cache metadata Google Drive agar Pustaka Konten selalu membaca PostgreSQL
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package drive

import (
	"context"
	"time"
)

// AssetRole memetakan peran file dalam konvensi folder /ContentHub/{Seri}/{ID_Konten}/.
type AssetRole string

const (
	RoleScriptMarkdown AssetRole = "script_md"
	RoleRawVideo       AssetRole = "raw_video"
	RoleFinalVertical  AssetRole = "final_vertical"
	RoleThumbnail      AssetRole = "thumbnail"
)

// CachedDriveAsset merepresentasikan baris tabel drive_assets di PostgreSQL.
type CachedDriveAsset struct {
	ID              string
	MasterContentID string
	DriveFileID     string
	FileName        string
	Role            AssetRole
	MimeType        string
	FileSizeBytes   int64
	ThumbnailURL    string
	ChecksumMD5     string
	LastSyncedAt    time.Time
}

// MetadataCacheRepository melayani pembacaan cepat Pustaka Konten tanpa memanggil API Google Drive.
type MetadataCacheRepository interface {
	ListByMasterContent(ctx context.Context, masterContentID string) ([]CachedDriveAsset, error)
	UpsertBatch(ctx context.Context, assets []CachedDriveAsset) error
}
