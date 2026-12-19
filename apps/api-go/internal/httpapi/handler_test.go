// ============================================================
// File      : handler_test.go
// Proyek    : ContentHub (apps/api-go/internal/httpapi)
// Deskripsi : Unit & integration test OpenAPI v1.2.0 Go HTTP API + packages/dsl-rust
//             (tanpa koneksi ke DATABASE_URL nyata)
// ============================================================

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/auth"
	"github.com/contenthub/monorepo/apps/api-go/internal/db"
	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/httpapi"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

const testCompliantScript = `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`

const testNonCompliantScript = `[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti dulu ya teman-teman!

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar dalam kompleksitas logaritmik.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_CUE 30.0-36.0s]
Tampilkan cuplikan layar terminal berjalan biasa.`

type inMemoryLibraryStore struct {
	mu                     sync.Mutex
	seq                    int
	series                 map[string]library.Series
	seriesOrder            []string
	contents               map[string]library.MasterContent
	contentOrder           []string
	validations            map[string][]library.ValidationRunResult
	assets                 map[string][]library.DriveAsset
	assetByDriveID         map[string]string
	socialAccounts         map[string]library.SocialAccount
	socialAccountOrder     []string
	socialAccountSecrets   map[string]inMemoryTokenPair
	publications           map[string]library.Publication
	failWithDBUnavailable  bool
	onBeforeSaveValidation func(contentID string, expectedVersion int)
	onBeforeLinkAsset      func(contentID string, expectedVersion int)
}

type inMemoryTokenPair struct {
	ciphertext []byte
	nonce      []byte
}

func newInMemoryStore() *inMemoryLibraryStore {
	return &inMemoryLibraryStore{
		series:               make(map[string]library.Series),
		contents:             make(map[string]library.MasterContent),
		validations:          make(map[string][]library.ValidationRunResult),
		assets:               make(map[string][]library.DriveAsset),
		assetByDriveID:       make(map[string]string),
		socialAccounts:       make(map[string]library.SocialAccount),
		socialAccountSecrets: make(map[string]inMemoryTokenPair),
		publications:         make(map[string]library.Publication),
	}
}

func (s *inMemoryLibraryStore) nextUUID() string {
	s.seq++
	return fmt.Sprintf("10000000-0000-4000-8000-%012d", s.seq)
}

func (s *inMemoryLibraryStore) ensureAvailable() error {
	if s.failWithDBUnavailable {
		return db.NewUnavailableError("Variabel lingkungan DATABASE_URL belum diatur.", "DATABASE_URL missing", nil)
	}
	return nil
}

func (s *inMemoryLibraryStore) Ping(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureAvailable()
}

func (s *inMemoryLibraryStore) ListSeries(ctx context.Context, workspaceID string) ([]library.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return nil, err
	}
	out := make([]library.Series, 0)
	for i := len(s.seriesOrder) - 1; i >= 0; i-- {
		item := s.series[s.seriesOrder[i]]
		if item.WorkspaceID == workspaceID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *inMemoryLibraryStore) CreateSeries(ctx context.Context, input library.CreateSeriesInput) (library.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.Series{}, err
	}
	item := library.Series{
		ID:          s.nextUUID(),
		WorkspaceID: input.WorkspaceID,
		Name:        input.Name,
		Description: input.Description,
		CreatedAt:   time.Now().UTC(),
	}
	s.series[item.ID] = item
	s.seriesOrder = append(s.seriesOrder, item.ID)
	return item, nil
}

func (s *inMemoryLibraryStore) ListContents(ctx context.Context, workspaceID, seriesID, status string) ([]library.MasterContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return nil, err
	}
	out := make([]library.MasterContent, 0)
	for i := len(s.contentOrder) - 1; i >= 0; i-- {
		item := s.contents[s.contentOrder[i]]
		if item.WorkspaceID != workspaceID {
			continue
		}
		if seriesID != "" && (item.SeriesID == nil || *item.SeriesID != seriesID) {
			continue
		}
		if status != "" && item.Status != status {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *inMemoryLibraryStore) GetContent(ctx context.Context, id string) (library.MasterContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.MasterContent{}, err
	}
	if !library.IsValidUUID(id) {
		return library.MasterContent{}, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	found, ok := s.contents[id]
	if !ok {
		return library.MasterContent{}, library.ErrNotFound
	}
	return found, nil
}

func (s *inMemoryLibraryStore) CreateContent(ctx context.Context, input library.CreateContentInput) (library.MasterContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.MasterContent{}, err
	}
	now := time.Now().UTC()
	var seriesName *string
	if input.SeriesID != nil {
		if ser, ok := s.series[*input.SeriesID]; ok {
			name := ser.Name
			seriesName = &name
		}
	}
	status := "idea"
	if strings.TrimSpace(input.ScriptDSL) != "" {
		status = "drafting_dsl"
	}
	item := library.MasterContent{
		ID:              s.nextUUID(),
		WorkspaceID:     input.WorkspaceID,
		SeriesID:        input.SeriesID,
		SeriesName:      seriesName,
		ParentContentID: input.ParentContentID,
		Title:           input.Title,
		ContentType:     input.ContentType,
		HookType:        input.HookType,
		ScriptDSL:       input.ScriptDSL,
		Status:          status,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.contents[item.ID] = item
	s.contentOrder = append(s.contentOrder, item.ID)
	return item, nil
}

func (s *inMemoryLibraryStore) UpdateContent(ctx context.Context, id string, input library.UpdateContentInput) (library.MasterContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.MasterContent{}, err
	}
	if !library.IsValidUUID(id) {
		return library.MasterContent{}, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	current, ok := s.contents[id]
	if !ok {
		return library.MasterContent{}, library.ErrNotFound
	}
	if current.Version != input.Version {
		return library.MasterContent{}, library.ErrConflict
	}

	nextSeriesID := current.SeriesID
	if input.HasSeriesID {
		nextSeriesID = input.SeriesID
	}
	var seriesName *string
	if nextSeriesID != nil {
		if ser, exists := s.series[*nextSeriesID]; exists {
			name := ser.Name
			seriesName = &name
		}
	}

	nextTitle := current.Title
	if input.Title != nil {
		nextTitle = *input.Title
	}
	nextType := current.ContentType
	if input.ContentType != nil {
		nextType = *input.ContentType
	}
	nextHook := current.HookType
	if input.HasHookType {
		nextHook = input.HookType
	}
	nextScript := current.ScriptDSL
	if input.ScriptDSL != nil {
		nextScript = *input.ScriptDSL
	}

	validationInputsChanged := nextScript != current.ScriptDSL || nextType != current.ContentType

	nextStatus := current.Status
	if input.Status != nil {
		nextStatus = *input.Status
	} else if validationInputsChanged && nextStatus == "validation_passed" {
		nextStatus = "drafting_dsl"
	}

	nextScore := current.LatestValidationScore
	nextPassed := current.LatestValidationPassed
	if validationInputsChanged {
		nextScore = nil
		nextPassed = nil
	}

	updated := library.MasterContent{
		ID:                     current.ID,
		WorkspaceID:            current.WorkspaceID,
		SeriesID:               nextSeriesID,
		SeriesName:             seriesName,
		ParentContentID:        current.ParentContentID,
		Title:                  nextTitle,
		ContentType:            nextType,
		HookType:               nextHook,
		ScriptDSL:              nextScript,
		Status:                 nextStatus,
		Version:                current.Version + 1,
		DriveFolderID:          current.DriveFolderID,
		LatestValidationScore:  nextScore,
		LatestValidationPassed: nextPassed,
		CreatedAt:              current.CreatedAt,
		UpdatedAt:              time.Now().UTC(),
	}
	s.contents[id] = updated
	return updated, nil
}

func (s *inMemoryLibraryStore) SaveValidationRun(
	ctx context.Context,
	contentID string,
	input library.SaveValidationInput,
	expectedVersion int,
) (library.ValidationRunResult, error) {
	if s.onBeforeSaveValidation != nil {
		s.onBeforeSaveValidation(contentID, expectedVersion)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.ValidationRunResult{}, err
	}
	current, ok := s.contents[contentID]
	if !ok {
		return library.ValidationRunResult{}, library.ErrNotFound
	}
	if current.Version != expectedVersion {
		return library.ValidationRunResult{}, library.ErrConflict
	}

	run := library.ValidationRunResult{
		ID:                 s.nextUUID(),
		MasterContentID:    contentID,
		ValidatorType:      "dsl",
		RulesetVersion:     input.RulesetVersion,
		Score:              input.Score,
		Passed:             input.Passed,
		HardFailureCount:   input.HardFailureCount,
		GuidelineCount:     input.GuidelineCount,
		EvaluatedRuleCount: input.EvaluatedRuleCount,
		ParseDiagnostics:   input.ParseDiagnostics,
		Issues:             input.Issues,
		CreatedAt:          time.Now().UTC(),
	}
	s.validations[contentID] = append([]library.ValidationRunResult{run}, s.validations[contentID]...)

	current.Status = "drafting_dsl"
	if input.Passed {
		current.Status = "validation_passed"
	}
	scoreCopy := input.Score
	passedCopy := input.Passed
	current.LatestValidationScore = &scoreCopy
	current.LatestValidationPassed = &passedCopy
	current.UpdatedAt = time.Now().UTC()
	s.contents[contentID] = current
	return run, nil
}

func (s *inMemoryLibraryStore) ListValidationRuns(ctx context.Context, contentID string) ([]library.ValidationRunResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return nil, err
	}
	if !library.IsValidUUID(contentID) {
		return nil, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	list := s.validations[contentID]
	if list == nil {
		return []library.ValidationRunResult{}, nil
	}
	return list, nil
}

func (s *inMemoryLibraryStore) ListContentAssets(ctx context.Context, contentID string) ([]library.DriveAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return nil, err
	}
	if !library.IsValidUUID(contentID) {
		return nil, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	if _, ok := s.contents[contentID]; !ok {
		return nil, library.ErrNotFound
	}
	list := s.assets[contentID]
	if list == nil {
		return []library.DriveAsset{}, nil
	}
	return append([]library.DriveAsset(nil), list...), nil
}

func (s *inMemoryLibraryStore) LinkContentAsset(
	ctx context.Context,
	contentID string,
	input library.LinkDriveAssetInput,
	expectedVersion int,
) (library.LinkedDriveAssetResponse, error) {
	if s.onBeforeLinkAsset != nil {
		s.onBeforeLinkAsset(contentID, expectedVersion)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.LinkedDriveAssetResponse{}, err
	}
	if !library.IsValidUUID(contentID) {
		return library.LinkedDriveAssetResponse{}, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	current, ok := s.contents[contentID]
	if !ok {
		return library.LinkedDriveAssetResponse{}, library.ErrNotFound
	}
	if current.Version != expectedVersion {
		return library.LinkedDriveAssetResponse{}, library.ErrConflict
	}
	if owner, exists := s.assetByDriveID[input.DriveFileID]; exists && owner != contentID {
		return library.LinkedDriveAssetResponse{}, library.ErrAssetConflict
	}

	role, err := library.ValidateAssetRole(input.AssetRole)
	if err != nil {
		return library.LinkedDriveAssetResponse{}, err
	}

	now := time.Now().UTC()
	var saved library.DriveAsset
	existingList := s.assets[contentID]
	updatedExisting := false
	for i := range existingList {
		if existingList[i].DriveFileID == input.DriveFileID {
			existingList[i].FileName = input.FileName
			existingList[i].AssetRole = role
			existingList[i].MimeType = input.MimeType
			existingList[i].FileSizeBytes = input.FileSizeBytes
			existingList[i].ThumbnailURL = input.ThumbnailURL
			existingList[i].LastSyncedAt = now
			saved = existingList[i]
			updatedExisting = true
			break
		}
	}
	if !updatedExisting {
		saved = library.DriveAsset{
			ID:              s.nextUUID(),
			MasterContentID: contentID,
			DriveFileID:     input.DriveFileID,
			FileName:        input.FileName,
			AssetRole:       role,
			MimeType:        input.MimeType,
			FileSizeBytes:   input.FileSizeBytes,
			ThumbnailURL:    input.ThumbnailURL,
			LastSyncedAt:    now,
		}
		s.assets[contentID] = append([]library.DriveAsset{saved}, existingList...)
	} else {
		s.assets[contentID] = existingList
	}
	s.assetByDriveID[input.DriveFileID] = contentID

	current.Version++
	current.UpdatedAt = now
	s.contents[contentID] = current

	return library.LinkedDriveAssetResponse{
		DriveAsset:     saved,
		ContentVersion: current.Version,
	}, nil
}

func (s *inMemoryLibraryStore) GetDashboardSummary(ctx context.Context, workspaceID string) (library.DashboardSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.DashboardSummary{}, err
	}

	summary := library.DashboardSummary{
		WorkspaceID:    workspaceID,
		BySeries:       []library.DashboardSeriesSummary{},
		RecentContents: []library.DashboardRecentContent{},
	}

	seriesBuckets := make(map[string]*library.DashboardSeriesSummary)
	for _, sID := range s.seriesOrder {
		ser := s.series[sID]
		if ser.WorkspaceID != workspaceID {
			continue
		}
		idCopy := ser.ID
		bucket := &library.DashboardSeriesSummary{
			SeriesID:   &idCopy,
			SeriesName: ser.Name,
		}
		seriesBuckets[ser.ID] = bucket
	}
	var noSeriesBucket *library.DashboardSeriesSummary

	var scoreSum int
	var recent []library.DashboardRecentContent

	addStatus := func(counts *library.DashboardStatusCounts, status string) {
		switch status {
		case library.StatusDraft:
			counts.Draft++
		case library.StatusPerluPerbaikan:
			counts.PerluPerbaikan++
		case library.StatusTervalidasi:
			counts.Tervalidasi++
		case library.StatusSiapUnggah:
			counts.SiapUnggah++
		}
	}

	for _, cID := range s.contentOrder {
		item := s.contents[cID]
		if item.WorkspaceID != workspaceID {
			continue
		}
		hasActiveValidation := item.LatestValidationScore != nil && item.LatestValidationPassed != nil
		activePassed := hasActiveValidation && *item.LatestValidationPassed

		videoCount := 0
		for _, a := range s.assets[item.ID] {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.MimeType)), "video/") {
				videoCount++
			}
		}

		derived := library.DeriveContentProgressStatus(hasActiveValidation, activePassed, videoCount)
		summary.TotalContents++
		addStatus(&summary.StatusCounts, derived)

		if hasActiveValidation {
			summary.ActiveValidatedCount++
			scoreSum += *item.LatestValidationScore
		}

		if item.SeriesID != nil {
			if bucket, ok := seriesBuckets[*item.SeriesID]; ok {
				bucket.TotalContents++
				addStatus(&bucket.StatusCounts, derived)
			}
		} else {
			if noSeriesBucket == nil {
				noSeriesBucket = &library.DashboardSeriesSummary{
					SeriesID:   nil,
					SeriesName: "Tanpa Seri",
				}
			}
			noSeriesBucket.TotalContents++
			addStatus(&noSeriesBucket.StatusCounts, derived)
		}

		recent = append(recent, library.DashboardRecentContent{
			ID:                    item.ID,
			Title:                 item.Title,
			SeriesID:              item.SeriesID,
			SeriesName:            item.SeriesName,
			ContentType:           item.ContentType,
			DerivedStatus:         derived,
			LatestValidationScore: item.LatestValidationScore,
			VideoAssetCount:       videoCount,
			UpdatedAt:             item.UpdatedAt,
		})
	}

	if summary.ActiveValidatedCount > 0 {
		avg := math.Round((float64(scoreSum)/float64(summary.ActiveValidatedCount))*10) / 10
		summary.AverageValidationScore = &avg
	}

	for _, bucket := range seriesBuckets {
		summary.BySeries = append(summary.BySeries, *bucket)
	}
	sort.Slice(summary.BySeries, func(i, j int) bool {
		if summary.BySeries[i].TotalContents != summary.BySeries[j].TotalContents {
			return summary.BySeries[i].TotalContents > summary.BySeries[j].TotalContents
		}
		return summary.BySeries[i].SeriesName < summary.BySeries[j].SeriesName
	})
	if noSeriesBucket != nil {
		summary.BySeries = append(summary.BySeries, *noSeriesBucket)
	}

	sort.Slice(recent, func(i, j int) bool {
		if !recent[i].UpdatedAt.Equal(recent[j].UpdatedAt) {
			return recent[i].UpdatedAt.After(recent[j].UpdatedAt)
		}
		return recent[i].ID > recent[j].ID
	})
	if len(recent) > 5 {
		recent = recent[:5]
	}
	if recent != nil {
		summary.RecentContents = recent
	}

	return summary, nil
}

func (s *inMemoryLibraryStore) ListSocialAccounts(ctx context.Context) ([]library.SocialAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return nil, err
	}
	out := make([]library.SocialAccount, 0, len(s.socialAccountOrder))
	for i := len(s.socialAccountOrder) - 1; i >= 0; i-- {
		out = append(out, s.socialAccounts[s.socialAccountOrder[i]])
	}
	return out, nil
}

func (s *inMemoryLibraryStore) CreateSocialAccount(ctx context.Context, input library.CreateSocialAccountInput) (library.SocialAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.SocialAccount{}, err
	}
	platform, err := library.ValidatePublicationPlatform(input.Platform)
	if err != nil {
		return library.SocialAccount{}, err
	}
	for _, existing := range s.socialAccounts {
		if existing.Platform == platform && existing.ExternalAccountID == input.ExternalAccountID {
			return library.SocialAccount{}, library.ErrSocialAccountAlreadyExists
		}
	}
	now := time.Now().UTC()
	item := library.SocialAccount{
		ID:                s.nextUUID(),
		Platform:          platform,
		ExternalAccountID: input.ExternalAccountID,
		DisplayName:       input.DisplayName,
		Status:            library.SocialAccountStatusActive,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	s.socialAccounts[item.ID] = item
	s.socialAccountOrder = append(s.socialAccountOrder, item.ID)
	s.socialAccountSecrets[item.ID] = inMemoryTokenPair{
		ciphertext: append([]byte(nil), input.TokenCiphertext...),
		nonce:      append([]byte(nil), input.TokenNonce...),
	}
	return item, nil
}

func (s *inMemoryLibraryStore) DisableSocialAccount(ctx context.Context, id string) (library.SocialAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.SocialAccount{}, err
	}
	if !library.IsValidUUID(id) {
		return library.SocialAccount{}, errors.Join(library.ErrInvalidInput, errors.New("id akun sosial media tidak valid"))
	}
	item, ok := s.socialAccounts[id]
	if !ok {
		return library.SocialAccount{}, library.ErrSocialAccountNotFound
	}
	item.Status = library.SocialAccountStatusDisabled
	item.UpdatedAt = time.Now().UTC()
	s.socialAccounts[id] = item
	delete(s.socialAccountSecrets, id)
	return item, nil
}

func (s *inMemoryLibraryStore) CreatePublication(ctx context.Context, contentID string, input library.CreatePublicationInput) (library.QueuedPublicationContext, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.QueuedPublicationContext{}, err
	}
	if !library.IsValidUUID(contentID) {
		return library.QueuedPublicationContext{}, errors.Join(library.ErrInvalidInput, errors.New("id konten tidak valid"))
	}
	if !library.IsValidUUID(input.AssetID) {
		return library.QueuedPublicationContext{}, errors.Join(library.ErrInvalidInput, errors.New("asset_id harus berformat UUID yang valid"))
	}
	if !library.IsValidUUID(input.AccountID) {
		return library.QueuedPublicationContext{}, errors.Join(library.ErrInvalidInput, errors.New("account_id harus berformat UUID yang valid"))
	}
	platform, err := library.ValidatePublicationPlatform(input.Platform)
	if err != nil {
		return library.QueuedPublicationContext{}, err
	}

	content, ok := s.contents[contentID]
	if !ok {
		return library.QueuedPublicationContext{}, library.ErrNotFound
	}

	hasActiveVal := content.LatestValidationPassed != nil
	activePassed := hasActiveVal && *content.LatestValidationPassed
	videoCount := 0
	var targetAsset *library.DriveAsset
	for _, a := range s.assets[contentID] {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.MimeType)), "video/") {
			videoCount++
		}
		if a.ID == input.AssetID {
			copied := a
			targetAsset = &copied
		}
	}

	if library.DeriveContentProgressStatus(hasActiveVal, activePassed, videoCount) != library.StatusSiapUnggah {
		return library.QueuedPublicationContext{}, library.ErrContentNotReadyToPublish
	}
	if targetAsset == nil {
		return library.QueuedPublicationContext{}, library.ErrAssetNotFound
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(targetAsset.MimeType)), "video/") {
		return library.QueuedPublicationContext{}, library.ErrAssetNotVideo
	}

	account, ok := s.socialAccounts[input.AccountID]
	if !ok || account.Platform != platform {
		return library.QueuedPublicationContext{}, library.ErrSocialAccountNotFound
	}
	secretPair, hasSecret := s.socialAccountSecrets[input.AccountID]
	if account.Status != library.SocialAccountStatusActive || !hasSecret || len(secretPair.ciphertext) == 0 || len(secretPair.nonce) == 0 {
		return library.QueuedPublicationContext{}, library.ErrSocialAccountDisabled
	}

	for _, existing := range s.publications {
		sameAccount := existing.SocialAccountID != nil && *existing.SocialAccountID == account.ID
		if existing.DriveAssetID == targetAsset.ID &&
			existing.Platform == platform &&
			sameAccount &&
			(existing.Status == library.PublicationStatusQueued || existing.Status == library.PublicationStatusProcessing) {
			return library.QueuedPublicationContext{}, library.ErrPublicationActiveConflict
		}
	}

	now := time.Now().UTC()
	accID := account.ID
	pub := library.Publication{
		ID:              s.nextUUID(),
		MasterContentID: contentID,
		DriveAssetID:    targetAsset.ID,
		SocialAccountID: &accID,
		Platform:        platform,
		Status:          library.PublicationStatusQueued,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.publications[pub.ID] = pub

	return library.QueuedPublicationContext{
		Publication:       pub,
		DriveFileID:       targetAsset.DriveFileID,
		FileSizeBytes:     targetAsset.FileSizeBytes,
		MimeType:          targetAsset.MimeType,
		ExternalAccountID: account.ExternalAccountID,
		TokenCiphertext:   append([]byte(nil), secretPair.ciphertext...),
		TokenNonce:        append([]byte(nil), secretPair.nonce...),
	}, nil
}

func (s *inMemoryLibraryStore) GetPublication(ctx context.Context, id string) (library.Publication, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return library.Publication{}, err
	}
	if !library.IsValidUUID(id) {
		return library.Publication{}, errors.Join(library.ErrInvalidInput, errors.New("id publikasi tidak valid"))
	}
	pub, ok := s.publications[id]
	if !ok {
		return library.Publication{}, library.ErrPublicationNotFound
	}
	return pub, nil
}

func (s *inMemoryLibraryStore) UpdatePublicationStatus(ctx context.Context, id string, input library.UpdatePublicationStatusInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureAvailable(); err != nil {
		return err
	}
	pub, ok := s.publications[id]
	if !ok {
		return library.ErrPublicationNotFound
	}
	pub.Status = input.Status
	if input.ContainerID != nil {
		v := *input.ContainerID
		pub.ContainerID = &v
	}
	if input.MediaID != nil {
		v := *input.MediaID
		pub.MediaID = &v
	}
	pub.ErrorCode = input.ErrorCode
	pub.ErrorMessage = input.ErrorMessage
	pub.UpdatedAt = time.Now().UTC()
	s.publications[id] = pub
	return nil
}

type stubTokenVerifier struct {
	fn func(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error)
}

func (s stubTokenVerifier) Verify(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error) {
	return s.fn(ctx, idToken, expectedAudience)
}

func mustAuthSession(t *testing.T, baseURL string, client *http.Client) (string, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/auth/google", bytes.NewBufferString(`{"credential":"test-google-id-token"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", baseURL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d", resp.StatusCode)
	}
	setCookie := resp.Header.Get("Set-Cookie")
	if setCookie == "" {
		t.Fatalf("expected Set-Cookie header")
	}
	cookiePair := strings.Split(setCookie, ";")[0]
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode login body: %v", err)
	}
	return cookiePair, body.CSRFToken
}

func TestOpenAPIRoutesSeriesContentValidationAndOutage(t *testing.T) {
	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}
	authCtrl := auth.NewController(auth.Options{
		Getenv: mapEnv(map[string]string{
			"GOOGLE_CLIENT_ID": "test-client.apps.googleusercontent.com",
			"ALLOWED_EMAILS":   "editor@contenthub.test",
			"SESSION_SECRET":   "test-session-secret-for-openapi-suite",
		}),
		TokenVerifier: stubTokenVerifier{
			fn: func(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error) {
				if idToken != "test-google-id-token" {
					t.Fatalf("unexpected token: %s", idToken)
				}
				return auth.VerifiedGoogleIdentity{Sub: "sub-editor", Email: "editor@contenthub.test", Name: "Editor"}, nil
			},
		},
	})

	srv := httptest.NewServer(httpapi.NewRouter(repo, runner, authCtrl, nil))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	// 1. Healthz OK
	healthResp, err := client.Get(baseURL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	defer healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", healthResp.StatusCode)
	}
	var healthBody map[string]string
	_ = json.NewDecoder(healthResp.Body).Decode(&healthBody)
	if healthBody["status"] != "ok" || healthBody["validator"] != "rust-cli" {
		t.Fatalf("unexpected /healthz body: %+v", healthBody)
	}

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	doReq := func(method, path string, body any, withCSRF bool) *http.Response {
		var rBody *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rBody = bytes.NewReader(raw)
		} else {
			rBody = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, baseURL+path, rBody)
		req.Header.Set("Cookie", cookiePair)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if withCSRF {
			req.Header.Set("Origin", baseURL)
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return res
	}

	// 2. Create & list Series
	createSeriesRes := doReq(http.MethodPost, "/api/v1/series", map[string]any{
		"name":        "Bedah Backend",
		"description": "Seri arsitektur server",
	}, true)
	defer createSeriesRes.Body.Close()
	if createSeriesRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating series, got %d", createSeriesRes.StatusCode)
	}
	var createdSeries library.Series
	_ = json.NewDecoder(createSeriesRes.Body).Decode(&createdSeries)
	if createdSeries.Name != "Bedah Backend" {
		t.Fatalf("unexpected series name: %s", createdSeries.Name)
	}

	listSeriesRes := doReq(http.MethodGet, "/api/v1/series", nil, false)
	defer listSeriesRes.Body.Close()
	if listSeriesRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 listing series, got %d", listSeriesRes.StatusCode)
	}
	var listSeriesBody struct {
		Data []library.Series `json:"data"`
	}
	_ = json.NewDecoder(listSeriesRes.Body).Decode(&listSeriesBody)
	if len(listSeriesBody.Data) != 1 {
		t.Fatalf("expected 1 series, got %d", len(listSeriesBody.Data))
	}

	// 3. Create MasterContent, validate via Rust CLI, inspect validations
	createContentRes := doReq(http.MethodPost, "/api/v1/contents", map[string]any{
		"series_id":    createdSeries.ID,
		"title":        "Connection Pool PostgreSQL",
		"content_type": "education",
		"script_dsl":   testCompliantScript,
	}, true)
	defer createContentRes.Body.Close()
	if createContentRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating content, got %d", createContentRes.StatusCode)
	}
	var createdContent library.MasterContent
	_ = json.NewDecoder(createContentRes.Body).Decode(&createdContent)
	if createdContent.SeriesName == nil || *createdContent.SeriesName != "Bedah Backend" || createdContent.Version != 1 {
		t.Fatalf("unexpected created content: %+v", createdContent)
	}

	validateRes := doReq(http.MethodPost, "/api/v1/contents/"+createdContent.ID+"/validate", map[string]any{
		"default_platform": "tiktok",
		"version":          createdContent.Version,
	}, true)
	defer validateRes.Body.Close()
	if validateRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 validating content, got %d", validateRes.StatusCode)
	}
	var run library.ValidationRunResult
	_ = json.NewDecoder(validateRes.Body).Decode(&run)
	if !run.Passed || run.Score != 100 {
		t.Fatalf("expected passed=true score=100, got passed=%v score=%d", run.Passed, run.Score)
	}

	historyRes := doReq(http.MethodGet, "/api/v1/contents/"+createdContent.ID+"/validations", nil, false)
	defer historyRes.Body.Close()
	if historyRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 listing validations, got %d", historyRes.StatusCode)
	}
	var historyBody struct {
		Data []library.ValidationRunResult `json:"data"`
	}
	_ = json.NewDecoder(historyRes.Body).Decode(&historyBody)
	if len(historyBody.Data) != 1 || historyBody.Data[0].ID != run.ID {
		t.Fatalf("unexpected validation history: %+v", historyBody.Data)
	}

	// 4a. PATCH without version -> 400
	missingVerRes := doReq(http.MethodPatch, "/api/v1/contents/"+createdContent.ID, map[string]any{
		"title": "Tanpa Version",
	}, true)
	missingVerRes.Body.Close()
	if missingVerRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when version is missing, got %d", missingVerRes.StatusCode)
	}

	// 4b. PATCH with unchanged script_dsl & content_type preserves score & status, bumps version
	noopPatchRes := doReq(http.MethodPatch, "/api/v1/contents/"+createdContent.ID, map[string]any{
		"version":      createdContent.Version,
		"title":        "Connection Pool PostgreSQL (Revisi Judul)",
		"content_type": "education",
		"script_dsl":   testCompliantScript,
	}, true)
	defer noopPatchRes.Body.Close()
	if noopPatchRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on noop patch, got %d", noopPatchRes.StatusCode)
	}
	var unchangedPatched library.MasterContent
	_ = json.NewDecoder(noopPatchRes.Body).Decode(&unchangedPatched)
	if unchangedPatched.Version != 2 || unchangedPatched.Status != "validation_passed" ||
		unchangedPatched.LatestValidationScore == nil || *unchangedPatched.LatestValidationScore != 100 ||
		unchangedPatched.LatestValidationPassed == nil || !*unchangedPatched.LatestValidationPassed {
		t.Fatalf("unexpected noop patch result: %+v", unchangedPatched)
	}

	// 4c. Two-user lost-update check: stale version=1 gets 409 and does NOT overwrite
	stalePatchRes := doReq(http.MethodPatch, "/api/v1/contents/"+createdContent.ID, map[string]any{
		"version":    1,
		"title":      "Timpaan User B (Harus Ditolak)",
		"script_dsl": "Naskah lama dari user B",
	}, true)
	defer stalePatchRes.Body.Close()
	if stalePatchRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale patch, got %d", stalePatchRes.StatusCode)
	}
	var staleBody map[string]string
	_ = json.NewDecoder(stalePatchRes.Body).Decode(&staleBody)
	if staleBody["code"] != "VERSION_CONFLICT" || staleBody["error"] != "Naskah ini sudah diubah orang lain" {
		t.Fatalf("unexpected 409 body: %+v", staleBody)
	}

	afterConflictRes := doReq(http.MethodGet, "/api/v1/contents/"+createdContent.ID, nil, false)
	defer afterConflictRes.Body.Close()
	var afterConflictContent library.MasterContent
	_ = json.NewDecoder(afterConflictRes.Body).Decode(&afterConflictContent)
	if afterConflictContent.Version != 2 || afterConflictContent.Title != "Connection Pool PostgreSQL (Revisi Judul)" {
		t.Fatalf("conflict patch mutated content: %+v", afterConflictContent)
	}

	// 4d. PATCH with changed script_dsl clears latest_validation_score/passed and resets status
	patchRes := doReq(http.MethodPatch, "/api/v1/contents/"+createdContent.ID, map[string]any{
		"version":    unchangedPatched.Version,
		"script_dsl": testNonCompliantScript,
	}, true)
	defer patchRes.Body.Close()
	if patchRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on script edit patch, got %d", patchRes.StatusCode)
	}
	var patched library.MasterContent
	_ = json.NewDecoder(patchRes.Body).Decode(&patched)
	if patched.Version != 3 || patched.Status != "drafting_dsl" ||
		patched.LatestValidationScore != nil || patched.LatestValidationPassed != nil {
		t.Fatalf("expected cleared score/passed and drafting_dsl, got %+v", patched)
	}

	// Verify list also returns JSON null for cleared validation fields
	listAfterRes := doReq(http.MethodGet, "/api/v1/contents", nil, false)
	defer listAfterRes.Body.Close()
	var listRaw struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.NewDecoder(listAfterRes.Body).Decode(&listRaw)
	if val, exists := listRaw.Data[0]["latest_validation_score"]; !exists || val != nil {
		t.Fatalf("expected latest_validation_score: null in list response, got exists=%v val=%v", exists, val)
	}

	// 4e. Validate with stale version=2 -> 409 and does NOT save a validation run
	staleValRes := doReq(http.MethodPost, "/api/v1/contents/"+createdContent.ID+"/validate", map[string]any{
		"default_platform": "tiktok",
		"version":          2,
	}, true)
	staleValRes.Body.Close()
	if staleValRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale validate, got %d", staleValRes.StatusCode)
	}
	histAfterStale := doReq(http.MethodGet, "/api/v1/contents/"+createdContent.ID+"/validations", nil, false)
	defer histAfterStale.Body.Close()
	var histAfterStaleBody struct {
		Data []library.ValidationRunResult `json:"data"`
	}
	_ = json.NewDecoder(histAfterStale.Body).Decode(&histAfterStaleBody)
	if len(histAfterStaleBody.Data) != 1 {
		t.Fatalf("expected 1 run after stale validate, got %d", len(histAfterStaleBody.Data))
	}

	// 4f. Re-validate with version=3, then change only content_type -> score cleared
	revalRes := doReq(http.MethodPost, "/api/v1/contents/"+createdContent.ID+"/validate", map[string]any{
		"default_platform": "tiktok",
		"version":          patched.Version,
	}, true)
	defer revalRes.Body.Close()
	if revalRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on revalidate, got %d", revalRes.StatusCode)
	}
	var secondRun library.ValidationRunResult
	_ = json.NewDecoder(revalRes.Body).Decode(&secondRun)
	if secondRun.Passed {
		t.Fatalf("expected non-compliant script to fail revalidation")
	}

	schemaChangeRes := doReq(http.MethodPatch, "/api/v1/contents/"+createdContent.ID, map[string]any{
		"version":      patched.Version,
		"content_type": "viral",
	}, true)
	defer schemaChangeRes.Body.Close()
	if schemaChangeRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on content_type change, got %d", schemaChangeRes.StatusCode)
	}
	var schemaChanged library.MasterContent
	_ = json.NewDecoder(schemaChangeRes.Body).Decode(&schemaChanged)
	if schemaChanged.Version != 4 || schemaChanged.LatestValidationScore != nil || schemaChanged.LatestValidationPassed != nil {
		t.Fatalf("expected cleared validation fields after content_type change, got %+v", schemaChanged)
	}

	// 5. Input validation, malformed JSON, body size, & 404 checks
	badFieldRes := doReq(http.MethodPost, "/api/v1/series", map[string]any{
		"name":       "Valid Name",
		"unexpected": true,
	}, true)
	badFieldRes.Body.Close()
	if badFieldRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unexpected field, got %d", badFieldRes.StatusCode)
	}

	notFoundRes := doReq(http.MethodGet, "/api/v1/contents/99999999-9999-4999-8999-999999999999", nil, false)
	notFoundRes.Body.Close()
	if notFoundRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing content, got %d", notFoundRes.StatusCode)
	}

	unknownV1Res := doReq(http.MethodGet, "/api/v1/does-not-exist", nil, false)
	unknownV1Res.Body.Close()
	if unknownV1Res.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown /api/v1 route, got %d", unknownV1Res.StatusCode)
	}

	unknownAPIRes := doReq(http.MethodGet, "/api/does-not-exist", nil, false)
	unknownAPIRes.Body.Close()
	if unknownAPIRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown /api route, got %d", unknownAPIRes.StatusCode)
	}

	// Malformed JSON -> 400
	malformedReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/series", bytes.NewBufferString(`{"name":`))
	malformedReq.Header.Set("Content-Type", "application/json")
	malformedReq.Header.Set("Cookie", cookiePair)
	malformedReq.Header.Set("Origin", baseURL)
	malformedReq.Header.Set("X-CSRF-Token", csrfToken)
	malformedRes, _ := client.Do(malformedReq)
	malformedRes.Body.Close()
	if malformedRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", malformedRes.StatusCode)
	}

	// Oversized body > 1MB -> 413
	hugePayload := fmt.Sprintf(`{"name":"Valid","description":"%s"}`, strings.Repeat("a", (1<<20)+64))
	hugeReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/series", bytes.NewBufferString(hugePayload))
	hugeReq.Header.Set("Content-Type", "application/json")
	hugeReq.Header.Set("Cookie", cookiePair)
	hugeReq.Header.Set("Origin", baseURL)
	hugeReq.Header.Set("X-CSRF-Token", csrfToken)
	hugeRes, _ := client.Do(hugeReq)
	hugeRes.Body.Close()
	if hugeRes.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized body, got %d", hugeRes.StatusCode)
	}

	// 6. Database unavailable returns 503 DATABASE_UNAVAILABLE cleanly
	repo.mu.Lock()
	repo.failWithDBUnavailable = true
	repo.mu.Unlock()

	outageRes := doReq(http.MethodGet, "/api/v1/series", nil, false)
	defer outageRes.Body.Close()
	if outageRes.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on DB outage, got %d", outageRes.StatusCode)
	}
	var outageBody map[string]string
	_ = json.NewDecoder(outageRes.Body).Decode(&outageBody)
	if outageBody["code"] != "DATABASE_UNAVAILABLE" {
		t.Fatalf("expected code DATABASE_UNAVAILABLE, got %+v", outageBody)
	}
}

func TestValidateMidValidationRaceReturns409(t *testing.T) {
	repo := newInMemoryStore()
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}
	authCtrl := auth.NewController(auth.Options{
		Getenv: mapEnv(map[string]string{
			"GOOGLE_CLIENT_ID": "test-client.apps.googleusercontent.com",
			"ALLOWED_EMAILS":   "editor@contenthub.test",
			"SESSION_SECRET":   "test-session-secret-mid-validation-race",
		}),
		TokenVerifier: stubTokenVerifier{
			fn: func(ctx context.Context, idToken, expectedAudience string) (auth.VerifiedGoogleIdentity, error) {
				return auth.VerifiedGoogleIdentity{Sub: "sub-editor", Email: "editor@contenthub.test", Name: "Editor"}, nil
			},
		},
	})

	srv := httptest.NewServer(httpapi.NewRouter(repo, runner, authCtrl, nil))
	defer srv.Close()
	client := srv.Client()
	baseURL := srv.URL

	cookiePair, csrfToken := mustAuthSession(t, baseURL, client)

	createBody, _ := json.Marshal(map[string]any{
		"title":        "Uji Race Validasi",
		"content_type": "education",
		"script_dsl":   testCompliantScript,
	})
	createReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Cookie", cookiePair)
	createReq.Header.Set("Origin", baseURL)
	createReq.Header.Set("X-CSRF-Token", csrfToken)
	createRes, err := client.Do(createReq)
	if err != nil {
		t.Fatalf("create content failed: %v", err)
	}
	var created library.MasterContent
	_ = json.NewDecoder(createRes.Body).Decode(&created)
	createRes.Body.Close()
	if created.Version != 1 {
		t.Fatalf("expected version 1, got %d", created.Version)
	}

	// Simulasikan race tepat setelah GetContent dibaca dan sebelum SaveValidationRun menyimpan
	repo.onBeforeSaveValidation = func(contentID string, expectedVersion int) {
		repo.onBeforeSaveValidation = nil
		concurrentScript := testNonCompliantScript
		_, _ = repo.UpdateContent(context.Background(), contentID, library.UpdateContentInput{
			Version:   expectedVersion,
			ScriptDSL: &concurrentScript,
		})
	}

	valReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/contents/"+created.ID+"/validate", bytes.NewBufferString(`{"default_platform":"tiktok"}`))
	valReq.Header.Set("Content-Type", "application/json")
	valReq.Header.Set("Cookie", cookiePair)
	valReq.Header.Set("Origin", baseURL)
	valReq.Header.Set("X-CSRF-Token", csrfToken)
	valRes, err := client.Do(valReq)
	if err != nil {
		t.Fatalf("validate request failed: %v", err)
	}
	defer valRes.Body.Close()
	if valRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on mid-validation race, got %d", valRes.StatusCode)
	}
	var raceBody map[string]string
	_ = json.NewDecoder(valRes.Body).Decode(&raceBody)
	if raceBody["error"] != "Naskah ini sudah diubah orang lain" {
		t.Fatalf("unexpected 409 message: %+v", raceBody)
	}

	// Pastikan hasil validasi lama tidak tersimpan dan perubahan user lain tetap utuh
	runsReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/contents/"+created.ID+"/validations", nil)
	runsReq.Header.Set("Cookie", cookiePair)
	runsRes, err := client.Do(runsReq)
	if err != nil {
		t.Fatalf("get validations failed: %v", err)
	}
	defer runsRes.Body.Close()
	var runsBody struct {
		Data []library.ValidationRunResult `json:"data"`
	}
	_ = json.NewDecoder(runsRes.Body).Decode(&runsBody)
	if len(runsBody.Data) != 0 {
		t.Fatalf("expected 0 validation runs saved on conflict, got %d", len(runsBody.Data))
	}

	latestReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/contents/"+created.ID, nil)
	latestReq.Header.Set("Cookie", cookiePair)
	latestRes, err := client.Do(latestReq)
	if err != nil {
		t.Fatalf("get content failed: %v", err)
	}
	defer latestRes.Body.Close()
	var latest library.MasterContent
	_ = json.NewDecoder(latestRes.Body).Decode(&latest)
	if latest.Version != 2 || latest.ScriptDSL != testNonCompliantScript || latest.LatestValidationScore != nil {
		t.Fatalf("unexpected content state after race: %+v", latest)
	}
}
