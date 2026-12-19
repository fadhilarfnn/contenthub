// ============================================================
// File      : repository_test.go
// Proyek    : ContentHub (apps/api-go/internal/library)
// Deskripsi : Unit test deterministik optimistic locking & invalidasi skor
//             tanpa koneksi ke DATABASE_URL nyata.
// ============================================================

package library_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/dsl"
	"github.com/contenthub/monorepo/apps/api-go/internal/library"
	"github.com/jackc/pgx/v5"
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

type storedMasterRow struct {
	id                     string
	workspaceID            string
	seriesID               *string
	seriesName             *string
	parentContentID        *string
	title                  string
	contentType            string
	hookType               *string
	scriptDSL              string
	status                 string
	version                int
	driveFolderID          *string
	currentValidationRunID *string
	createdAt              time.Time
	updatedAt              time.Time
}

type storedRun struct {
	score  int
	passed bool
}

type recordedUpdate struct {
	sql    string
	params []any
}

type fakePoolProvider struct {
	pool *fakeSQLPool
}

func (p *fakePoolProvider) Ping(ctx context.Context) error { return nil }
func (p *fakePoolProvider) GetReadyPool(ctx context.Context) (library.SQLPool, error) {
	return p.pool, nil
}

type fakeSQLRow struct {
	scanFn func(dest ...any) error
}

func (r *fakeSQLRow) Scan(dest ...any) error {
	return r.scanFn(dest...)
}

type fakeSQLPool struct {
	t               *testing.T
	stored          *storedMasterRow
	runs            map[string]storedRun
	assets          map[string]library.DriveAsset
	publications    []storedPublicationRow
	recordedUpdates []recordedUpdate
	txEvents        []string
	nextRunSeq      int
	nextAssetSeq    int
}

type storedPublicationRow struct {
	id           string
	status       string
	errorCode    *string
	errorMessage *string
	updatedAt    time.Time
}

func (p *fakeSQLPool) Query(ctx context.Context, sql string, args ...any) (library.SQLRows, error) {
	return nil, fmt.Errorf("unexpected Query: %s", sql)
}

func (p *fakeSQLPool) QueryRow(ctx context.Context, sql string, args ...any) library.SQLRow {
	if strings.Contains(sql, "FROM master_contents mc") && strings.Contains(sql, "WHERE mc.id = $1::uuid") {
		if !strings.Contains(sql, "LEFT JOIN validation_runs vr ON vr.id = mc.current_validation_run_id") {
			p.t.Fatalf("expected LEFT JOIN on current_validation_run_id in SQL: %s", sql)
		}
		if !strings.Contains(sql, "mc.version") {
			p.t.Fatalf("expected mc.version in SQL: %s", sql)
		}
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*string) = p.stored.id
			*dest[1].(*string) = p.stored.workspaceID
			*dest[2].(**string) = p.stored.seriesID
			*dest[3].(**string) = p.stored.seriesName
			*dest[4].(**string) = p.stored.parentContentID
			*dest[5].(*string) = p.stored.title
			*dest[6].(*string) = p.stored.contentType
			*dest[7].(**string) = p.stored.hookType
			*dest[8].(*string) = p.stored.scriptDSL
			*dest[9].(*string) = p.stored.status
			*dest[10].(*int) = p.stored.version
			*dest[11].(**string) = p.stored.driveFolderID

			var scorePtr *int
			var passedPtr *bool
			if p.stored.currentValidationRunID != nil {
				if r, ok := p.runs[*p.stored.currentValidationRunID]; ok {
					s := r.score
					pa := r.passed
					scorePtr = &s
					passedPtr = &pa
				}
			}
			*dest[12].(**int) = scorePtr
			*dest[13].(**bool) = passedPtr
			*dest[14].(*time.Time) = p.stored.createdAt
			*dest[15].(*time.Time) = p.stored.updatedAt
			return nil
		}}
	}

	if strings.Contains(sql, "UPDATE publications") && strings.Contains(sql, "status IN ('queued', 'processing')") {
		p.recordedUpdates = append(p.recordedUpdates, recordedUpdate{sql: sql, params: args})
		errCode := args[0].(string)
		errMsg := args[1].(string)
		thresholdSec := args[2].(int64)
		cutoff := time.Now().UTC().Add(-time.Duration(thresholdSec) * time.Second)
		affected := 0
		for i := range p.publications {
			row := &p.publications[i]
			if (row.status == library.PublicationStatusQueued || row.status == library.PublicationStatusProcessing) &&
				row.updatedAt.Before(cutoff) {
				codeCopy := errCode
				msgCopy := errMsg
				row.status = library.PublicationStatusFailed
				row.errorCode = &codeCopy
				row.errorMessage = &msgCopy
				row.updatedAt = time.Now().UTC()
				affected++
			}
		}
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*int) = affected
			return nil
		}}
	}

	if strings.Contains(sql, "UPDATE master_contents") {
		if !regexp.MustCompile(`version\s*=\s*version\s*\+\s*1`).MatchString(sql) {
			p.t.Fatalf("expected atomic version increment in SQL: %s", sql)
		}
		if !regexp.MustCompile(`WHERE id = \$1::uuid\s+AND version = \$9::integer`).MatchString(sql) {
			p.t.Fatalf("expected version predicate in WHERE clause: %s", sql)
		}
		p.recordedUpdates = append(p.recordedUpdates, recordedUpdate{sql: sql, params: args})
		expectedVersion := args[8].(int)
		if p.stored.version != expectedVersion {
			return &fakeSQLRow{scanFn: func(dest ...any) error {
				return pgx.ErrNoRows
			}}
		}
		p.stored.seriesID = args[1].(*string)
		p.stored.title = args[2].(string)
		p.stored.contentType = args[3].(string)
		p.stored.hookType = args[4].(*string)
		p.stored.scriptDSL = args[5].(string)
		p.stored.status = args[6].(string)
		if args[7].(bool) {
			p.stored.currentValidationRunID = nil
		}
		p.stored.version++
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*string) = p.stored.id
			return nil
		}}
	}

	p.t.Fatalf("unexpected QueryRow SQL: %s", sql)
	return nil
}

func (p *fakeSQLPool) Begin(ctx context.Context) (library.SQLTx, error) {
	p.txEvents = append(p.txEvents, "BEGIN")
	p.nextRunSeq++
	nextID := fmt.Sprintf("11111111-1111-1111-1111-%012d", p.nextRunSeq)
	return &fakeSQLTx{
		pool:      p,
		nextRunID: nextID,
		active:    true,
	}, nil
}

type fakeSQLTx struct {
	pool           *fakeSQLPool
	nextRunID      string
	pendingRun     *storedRun
	pendingVersion *int
	pendingAsset   *library.DriveAsset
	active         bool
}

func (tx *fakeSQLTx) QueryRow(ctx context.Context, sql string, args ...any) library.SQLRow {
	if strings.Contains(sql, "INSERT INTO validation_runs") {
		score := args[2].(int)
		passed := args[3].(bool)
		tx.pendingRun = &storedRun{score: score, passed: passed}
		now := time.Now().UTC()
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*string) = tx.nextRunID
			*dest[1].(*time.Time) = now
			return nil
		}}
	}

	if strings.Contains(sql, "UPDATE master_contents") && strings.Contains(sql, "current_validation_run_id") {
		if !regexp.MustCompile(`WHERE id = \$1::uuid\s+AND version = \$4::integer`).MatchString(sql) {
			tx.pool.t.Fatalf("expected optimistic lock WHERE clause in SaveValidationRun: %s", sql)
		}
		expectedVersion := args[3].(int)
		if tx.pool.stored.version != expectedVersion {
			return &fakeSQLRow{scanFn: func(dest ...any) error {
				return pgx.ErrNoRows
			}}
		}
		tx.pool.stored.status = args[1].(string)
		runID := args[2].(string)
		tx.pool.stored.currentValidationRunID = &runID
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*string) = tx.pool.stored.id
			return nil
		}}
	}

	if strings.Contains(sql, "UPDATE master_contents") && strings.Contains(sql, "RETURNING version") {
		if !regexp.MustCompile(`WHERE id = \$1::uuid\s+AND version = \$2::integer`).MatchString(sql) {
			tx.pool.t.Fatalf("expected optimistic lock WHERE clause in LinkContentAsset: %s", sql)
		}
		expectedVersion := args[1].(int)
		if tx.pool.stored.version != expectedVersion {
			return &fakeSQLRow{scanFn: func(dest ...any) error {
				return pgx.ErrNoRows
			}}
		}
		nextVer := tx.pool.stored.version + 1
		tx.pendingVersion = &nextVer
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*int) = nextVer
			return nil
		}}
	}

	if strings.Contains(sql, "INSERT INTO drive_assets") {
		contentID := args[0].(string)
		driveFileID := args[1].(string)
		if existing, ok := tx.pool.assets[driveFileID]; ok && existing.MasterContentID != contentID {
			return &fakeSQLRow{scanFn: func(dest ...any) error {
				return pgx.ErrNoRows
			}}
		}
		tx.pool.nextAssetSeq++
		now := time.Now().UTC()
		asset := library.DriveAsset{
			ID:              fmt.Sprintf("22222222-2222-2222-2222-%012d", tx.pool.nextAssetSeq),
			MasterContentID: contentID,
			DriveFileID:     driveFileID,
			FileName:        args[2].(string),
			AssetRole:       args[3].(string),
			MimeType:        args[4].(string),
			FileSizeBytes:   args[5].(*int64),
			ThumbnailURL:    args[6].(*string),
			LastSyncedAt:    now,
		}
		tx.pendingAsset = &asset
		return &fakeSQLRow{scanFn: func(dest ...any) error {
			*dest[0].(*string) = asset.ID
			*dest[1].(*string) = asset.MasterContentID
			*dest[2].(*string) = asset.DriveFileID
			*dest[3].(*string) = asset.FileName
			*dest[4].(*string) = asset.AssetRole
			*dest[5].(*string) = asset.MimeType
			*dest[6].(**int64) = asset.FileSizeBytes
			*dest[7].(**string) = asset.ThumbnailURL
			*dest[8].(*time.Time) = asset.LastSyncedAt
			return nil
		}}
	}

	tx.pool.t.Fatalf("unexpected tx QueryRow SQL: %s", sql)
	return nil
}

func (tx *fakeSQLTx) Exec(ctx context.Context, sql string, args ...any) error {
	if strings.Contains(sql, "INSERT INTO validation_issues") {
		return nil
	}
	return fmt.Errorf("unexpected tx Exec SQL: %s", sql)
}

func (tx *fakeSQLTx) Commit(ctx context.Context) error {
	if !tx.active {
		return nil
	}
	tx.active = false
	tx.pool.txEvents = append(tx.pool.txEvents, "COMMIT")
	if tx.pendingRun != nil {
		tx.pool.runs[tx.nextRunID] = *tx.pendingRun
	}
	if tx.pendingVersion != nil {
		tx.pool.stored.version = *tx.pendingVersion
	}
	if tx.pendingAsset != nil {
		if tx.pool.assets == nil {
			tx.pool.assets = make(map[string]library.DriveAsset)
		}
		tx.pool.assets[tx.pendingAsset.DriveFileID] = *tx.pendingAsset
	}
	return nil
}

func (tx *fakeSQLTx) Rollback(ctx context.Context) error {
	if !tx.active {
		return nil
	}
	tx.active = false
	tx.pool.txEvents = append(tx.pool.txEvents, "ROLLBACK")
	tx.pendingRun = nil
	tx.pendingVersion = nil
	tx.pendingAsset = nil
	return nil
}

func TestRepositoryAtomicOptimisticLockingAndScoreInvalidation(t *testing.T) {
	contentID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	workspaceID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	initialRunID := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	now := time.Now().UTC()

	pool := &fakeSQLPool{
		t: t,
		stored: &storedMasterRow{
			id:                     contentID,
			workspaceID:            workspaceID,
			title:                  "Judul Awal",
			contentType:            "education",
			scriptDSL:              testCompliantScript,
			status:                 "validation_passed",
			version:                1,
			currentValidationRunID: &initialRunID,
			createdAt:              now,
			updatedAt:              now,
		},
		runs: map[string]storedRun{
			initialRunID: {score: 100, passed: true},
		},
	}

	repo := library.NewRepositoryWithProvider(&fakePoolProvider{pool: pool})
	ctx := context.Background()

	// 1. Save with matching version=1 and identical script_dsl/content_type -> bumps to version=2, keeps score
	newTitle := "Judul Revisi"
	sameType := "education"
	sameScript := testCompliantScript
	unchanged, err := repo.UpdateContent(ctx, contentID, library.UpdateContentInput{
		Version:     1,
		Title:       &newTitle,
		ContentType: &sameType,
		ScriptDSL:   &sameScript,
	})
	if err != nil {
		t.Fatalf("unexpected error on matching version update: %v", err)
	}
	if pool.recordedUpdates[0].params[7].(bool) != false || pool.recordedUpdates[0].params[8].(int) != 1 {
		t.Fatalf("unexpected SQL params on unchanged update: %+v", pool.recordedUpdates[0].params)
	}
	if unchanged.Version != 2 || unchanged.Status != "validation_passed" {
		t.Fatalf("expected version=2 status=validation_passed, got version=%d status=%s", unchanged.Version, unchanged.Status)
	}
	if unchanged.LatestValidationScore == nil || *unchanged.LatestValidationScore != 100 {
		t.Fatalf("expected preserved score 100, got %v", unchanged.LatestValidationScore)
	}
	if unchanged.LatestValidationPassed == nil || !*unchanged.LatestValidationPassed {
		t.Fatalf("expected preserved passed=true, got %v", unchanged.LatestValidationPassed)
	}

	// 2. Stale save with version=1 (now DB is version=2) -> ErrConflict and changes nothing
	staleTitle := "Timpaan Stale"
	staleScript := "Berubah diam-diam"
	_, err = repo.UpdateContent(ctx, contentID, library.UpdateContentInput{
		Version:   1,
		Title:     &staleTitle,
		ScriptDSL: &staleScript,
	})
	if !errors.Is(err, library.ErrConflict) {
		t.Fatalf("expected ErrConflict on stale update, got %v", err)
	}
	if pool.stored.version != 2 || pool.stored.title != "Judul Revisi" || pool.stored.scriptDSL != testCompliantScript {
		t.Fatalf("stale update mutated stored state: %+v", pool.stored)
	}

	// 3. Save with matching version=2 & modified script_dsl -> bumps to version=3, clears current_validation_run_id
	editedScript := testCompliantScript + "\n# tambahan"
	scriptEdited, err := repo.UpdateContent(ctx, contentID, library.UpdateContentInput{
		Version:   2,
		ScriptDSL: &editedScript,
	})
	if err != nil {
		t.Fatalf("unexpected error updating script: %v", err)
	}
	if pool.recordedUpdates[2].params[7].(bool) != true {
		t.Fatalf("expected validationInputsChanged=true on script edit")
	}
	if scriptEdited.Version != 3 || scriptEdited.Status != "drafting_dsl" {
		t.Fatalf("expected version=3 status=drafting_dsl, got version=%d status=%s", scriptEdited.Version, scriptEdited.Status)
	}
	if scriptEdited.LatestValidationScore != nil || scriptEdited.LatestValidationPassed != nil {
		t.Fatalf("expected cleared validation score/passed, got score=%v passed=%v", scriptEdited.LatestValidationScore, scriptEdited.LatestValidationPassed)
	}

	// 4. Stale saveValidationRun (expectedVersion=2 when DB is version=3) -> ROLLBACK + ErrConflict, zero runs persisted
	runner, err := dsl.NewRunnerFromEnv()
	if err != nil {
		t.Fatalf("NewRunnerFromEnv failed: %v", err)
	}
	report, err := runner.ValidateScript(ctx, pool.stored.scriptDSL, pool.stored.contentType, "tiktok")
	if err != nil {
		t.Fatalf("ValidateScript failed: %v", err)
	}
	saveInput := library.SaveValidationInput{
		RulesetVersion:     report.RulesetVersion,
		Score:              report.Score,
		Passed:             report.Passed,
		HardFailureCount:   report.HardFailureCount,
		GuidelineCount:     report.GuidelineCount,
		EvaluatedRuleCount: report.EvaluatedRuleCount,
		ParseDiagnostics:   report.ParseDiagnostics,
		Issues:             report.Issues,
	}

	runsBefore := len(pool.runs)
	pool.txEvents = nil
	if _, err := repo.SaveValidationRun(ctx, contentID, saveInput, 2); !errors.Is(err, library.ErrConflict) {
		t.Fatalf("expected ErrConflict on stale SaveValidationRun, got %v", err)
	}
	if len(pool.txEvents) != 2 || pool.txEvents[0] != "BEGIN" || pool.txEvents[1] != "ROLLBACK" {
		t.Fatalf("expected BEGIN/ROLLBACK on stale SaveValidationRun, got %v", pool.txEvents)
	}
	if len(pool.runs) != runsBefore || pool.stored.currentValidationRunID != nil {
		t.Fatalf("expected zero runs persisted on rollback")
	}

	// 5. Matching saveValidationRun (expectedVersion=3) -> COMMIT succeeds
	pool.txEvents = nil
	savedRun, err := repo.SaveValidationRun(ctx, contentID, saveInput, 3)
	if err != nil {
		t.Fatalf("expected SaveValidationRun to succeed, got %v", err)
	}
	if len(pool.txEvents) != 2 || pool.txEvents[0] != "BEGIN" || pool.txEvents[1] != "COMMIT" {
		t.Fatalf("expected BEGIN/COMMIT on SaveValidationRun, got %v", pool.txEvents)
	}
	afterRevalidate, err := repo.GetContent(ctx, contentID)
	if err != nil {
		t.Fatalf("GetContent failed: %v", err)
	}
	if afterRevalidate.LatestValidationScore == nil || *afterRevalidate.LatestValidationScore != savedRun.Score {
		t.Fatalf("expected latest score %d, got %v", savedRun.Score, afterRevalidate.LatestValidationScore)
	}

	// 6. Save with matching version=3 & modified content_type -> bumps to version=4, clears current_validation_run_id
	viralType := "viral"
	schemaEdited, err := repo.UpdateContent(ctx, contentID, library.UpdateContentInput{
		Version:     3,
		ContentType: &viralType,
	})
	if err != nil {
		t.Fatalf("expected UpdateContent content_type change to succeed, got %v", err)
	}
	if schemaEdited.Version != 4 || schemaEdited.LatestValidationScore != nil || schemaEdited.LatestValidationPassed != nil {
		t.Fatalf("expected version=4 and nil validation fields after content_type change, got %+v", schemaEdited)
	}
}

func TestRepositoryLinkContentAssetOptimisticLocking(t *testing.T) {
	contentID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	otherContentID := "dddddddd-dddd-dddd-dddd-dddddddddddd"
	workspaceID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	now := time.Now().UTC()

	pool := &fakeSQLPool{
		t: t,
		stored: &storedMasterRow{
			id:          contentID,
			workspaceID: workspaceID,
			title:       "Naskah Dengan Aset Video",
			contentType: "education",
			scriptDSL:   testCompliantScript,
			status:      "validation_passed",
			version:     1,
			createdAt:   now,
			updatedAt:   now,
		},
		runs: map[string]storedRun{},
		assets: map[string]library.DriveAsset{
			"drive_file_owned_by_other": {
				ID:              "33333333-3333-3333-3333-333333333333",
				MasterContentID: otherContentID,
				DriveFileID:     "drive_file_owned_by_other",
				FileName:        "other.mp4",
				AssetRole:       "raw_video",
				MimeType:        "video/mp4",
				LastSyncedAt:    now,
			},
		},
	}

	repo := library.NewRepositoryWithProvider(&fakePoolProvider{pool: pool})
	ctx := context.Background()
	size := int64(2048000)

	// 1. Stale version -> ROLLBACK + ErrConflict, nothing saved
	pool.txEvents = nil
	_, err := repo.LinkContentAsset(ctx, contentID, library.LinkDriveAssetInput{
		DriveFileID:   "drive_file_1",
		FileName:      "video.mp4",
		AssetRole:     "raw_video",
		MimeType:      "video/mp4",
		FileSizeBytes: &size,
	}, 99)
	if !errors.Is(err, library.ErrConflict) {
		t.Fatalf("expected ErrConflict on stale version, got %v", err)
	}
	if len(pool.txEvents) != 2 || pool.txEvents[0] != "BEGIN" || pool.txEvents[1] != "ROLLBACK" {
		t.Fatalf("expected BEGIN/ROLLBACK on conflict, got %v", pool.txEvents)
	}
	if _, saved := pool.assets["drive_file_1"]; saved {
		t.Fatalf("expected no asset persisted on conflict")
	}

	// 2. Drive file owned by another content -> ROLLBACK + ErrAssetConflict, version stays 1
	pool.txEvents = nil
	_, err = repo.LinkContentAsset(ctx, contentID, library.LinkDriveAssetInput{
		DriveFileID:   "drive_file_owned_by_other",
		FileName:      "other.mp4",
		AssetRole:     "raw_video",
		MimeType:      "video/mp4",
		FileSizeBytes: &size,
	}, 1)
	if !errors.Is(err, library.ErrAssetConflict) {
		t.Fatalf("expected ErrAssetConflict for asset linked elsewhere, got %v", err)
	}
	if len(pool.txEvents) != 2 || pool.txEvents[0] != "BEGIN" || pool.txEvents[1] != "ROLLBACK" {
		t.Fatalf("expected BEGIN/ROLLBACK on asset conflict, got %v", pool.txEvents)
	}
	if pool.stored.version != 1 {
		t.Fatalf("expected version to stay 1 after rollback, got %d", pool.stored.version)
	}

	// 3. Matching version=1 -> COMMIT + version bumped to 2
	pool.txEvents = nil
	linked, err := repo.LinkContentAsset(ctx, contentID, library.LinkDriveAssetInput{
		DriveFileID:   "drive_file_1",
		FileName:      "video.mp4",
		AssetRole:     "raw_video",
		MimeType:      "video/mp4",
		FileSizeBytes: &size,
	}, 1)
	if err != nil {
		t.Fatalf("expected LinkContentAsset to succeed, got %v", err)
	}
	if len(pool.txEvents) != 2 || pool.txEvents[0] != "BEGIN" || pool.txEvents[1] != "COMMIT" {
		t.Fatalf("expected BEGIN/COMMIT on link success, got %v", pool.txEvents)
	}
	if linked.ContentVersion != 2 || pool.stored.version != 2 {
		t.Fatalf("expected ContentVersion=2, got %d (stored=%d)", linked.ContentVersion, pool.stored.version)
	}
	if _, saved := pool.assets["drive_file_1"]; !saved {
		t.Fatalf("expected drive_file_1 saved after commit")
	}
}

type singleQueryCapturePool struct {
	t             *testing.T
	queryRowCalls int
	queryCalls    int
	lastSQL       string
	lastArgs      []any
	seriesJSON    string
	recentJSON    string
	total         int
	draft         int
	perlu         int
	tervalidasi   int
	siap          int
	activeCount   int
	avgScore      *float64
}

func (p *singleQueryCapturePool) Query(ctx context.Context, sql string, args ...any) (library.SQLRows, error) {
	p.queryCalls++
	return nil, fmt.Errorf("unexpected Query call: %s", sql)
}

func (p *singleQueryCapturePool) QueryRow(ctx context.Context, sql string, args ...any) library.SQLRow {
	p.queryRowCalls++
	p.lastSQL = sql
	p.lastArgs = args
	return &fakeSQLRow{scanFn: func(dest ...any) error {
		*dest[0].(*int) = p.total
		*dest[1].(*int) = p.draft
		*dest[2].(*int) = p.perlu
		*dest[3].(*int) = p.tervalidasi
		*dest[4].(*int) = p.siap
		*dest[5].(*int) = p.activeCount
		*dest[6].(**float64) = p.avgScore
		*dest[7].(*string) = p.seriesJSON
		*dest[8].(*string) = p.recentJSON
		return nil
	}}
}

func (p *singleQueryCapturePool) Begin(ctx context.Context) (library.SQLTx, error) {
	return nil, errors.New("unexpected Begin call in read-only dashboard summary")
}

type captureProvider struct {
	pool *singleQueryCapturePool
}

func (c *captureProvider) Ping(ctx context.Context) error { return nil }
func (c *captureProvider) GetReadyPool(ctx context.Context) (library.SQLPool, error) {
	return c.pool, nil
}

func TestRepositoryGetDashboardSummarySingleAggregateQueryAndEmptyState(t *testing.T) {
	// 1. Data kosong -> tidak error, avg nil, slice non-nil []
	emptyPool := &singleQueryCapturePool{
		t:          t,
		seriesJSON: "[]",
		recentJSON: "[]",
	}
	repo := library.NewRepositoryWithProvider(&captureProvider{pool: emptyPool})

	summary, err := repo.GetDashboardSummary(context.Background(), "")
	if err != nil {
		t.Fatalf("expected empty dashboard summary to succeed, got %v", err)
	}
	if emptyPool.queryRowCalls != 1 || emptyPool.queryCalls != 0 {
		t.Fatalf("expected exactly 1 QueryRow and 0 Query calls, got QueryRow=%d Query=%d", emptyPool.queryRowCalls, emptyPool.queryCalls)
	}
	if !strings.Contains(emptyPool.lastSQL, "mc.current_validation_run_id") {
		t.Fatalf("expected SQL to join strictly on mc.current_validation_run_id")
	}
	if !strings.Contains(emptyPool.lastSQL, "LOWER(da.mime_type) LIKE 'video/%'") {
		t.Fatalf("expected SQL to count only video/* assets")
	}
	if summary.WorkspaceID != library.DefaultWorkspaceID || summary.TotalContents != 0 || summary.AverageValidationScore != nil {
		t.Fatalf("unexpected empty summary: %+v", summary)
	}
	if summary.BySeries == nil || len(summary.BySeries) != 0 {
		t.Fatalf("expected non-nil empty by_series, got %#v", summary.BySeries)
	}
	if summary.RecentContents == nil || len(summary.RecentContents) != 0 {
		t.Fatalf("expected non-nil empty recent_contents, got %#v", summary.RecentContents)
	}

	// 2. Populated aggregate decoding
	avg := 82.5
	popPool := &singleQueryCapturePool{
		t:           t,
		total:       4,
		draft:       1,
		perlu:       1,
		tervalidasi: 1,
		siap:        1,
		activeCount: 3,
		avgScore:    &avg,
		seriesJSON:  `[{"series_id":null,"series_name":"Tanpa Seri","total_contents":1,"status_counts":{"draft":1,"perlu_perbaikan":0,"tervalidasi":0,"siap_unggah":0}}]`,
		recentJSON:  `[{"id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","title":"Episode Final","series_id":null,"series_name":null,"content_type":"education","derived_status":"siap_unggah","latest_validation_score":100,"video_asset_count":1,"updated_at":"2026-12-19T04:00:00Z"}]`,
	}
	popRepo := library.NewRepositoryWithProvider(&captureProvider{pool: popPool})
	popSummary, err := popRepo.GetDashboardSummary(context.Background(), library.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("expected populated dashboard summary to succeed, got %v", err)
	}
	if popPool.queryRowCalls != 1 {
		t.Fatalf("expected single aggregate query, got %d calls", popPool.queryRowCalls)
	}
	if popSummary.AverageValidationScore == nil || *popSummary.AverageValidationScore != 82.5 {
		t.Fatalf("unexpected average score: %v", popSummary.AverageValidationScore)
	}
	if len(popSummary.BySeries) != 1 || popSummary.BySeries[0].SeriesName != "Tanpa Seri" {
		t.Fatalf("unexpected by_series: %+v", popSummary.BySeries)
	}
	if len(popSummary.RecentContents) != 1 || popSummary.RecentContents[0].DerivedStatus != library.StatusSiapUnggah {
		t.Fatalf("unexpected recent_contents: %+v", popSummary.RecentContents)
	}

	// 3. Domain status helper checks
	if got := library.DeriveContentProgressStatus(false, false, 2); got != library.StatusDraft {
		t.Fatalf("expected draft when no active validation, got %s", got)
	}
	if got := library.DeriveContentProgressStatus(true, false, 1); got != library.StatusPerluPerbaikan {
		t.Fatalf("expected perlu_perbaikan when validation failed, got %s", got)
	}
	if got := library.DeriveContentProgressStatus(true, true, 0); got != library.StatusTervalidasi {
		t.Fatalf("expected tervalidasi when passed without video, got %s", got)
	}
	if got := library.DeriveContentProgressStatus(true, true, 1); got != library.StatusSiapUnggah {
		t.Fatalf("expected siap_unggah when passed with video, got %s", got)
	}
}

func TestRepositoryFailStaleActivePublications(t *testing.T) {
	now := time.Now().UTC()
	prevCode := "OLD_ERR"
	prevMsg := "Error lama"

	pool := &fakeSQLPool{
		t: t,
		publications: []storedPublicationRow{
			{id: "pub-stale-queued", status: library.PublicationStatusQueued, updatedAt: now.Add(-20 * time.Minute)},
			{id: "pub-stale-processing", status: library.PublicationStatusProcessing, updatedAt: now.Add(-16 * time.Minute)},
			{id: "pub-fresh-processing", status: library.PublicationStatusProcessing, updatedAt: now.Add(-5 * time.Minute)},
			{id: "pub-old-published", status: library.PublicationStatusPublished, updatedAt: now.Add(-30 * time.Minute)},
			{id: "pub-old-failed", status: library.PublicationStatusFailed, errorCode: &prevCode, errorMessage: &prevMsg, updatedAt: now.Add(-30 * time.Minute)},
		},
	}
	repo := library.NewRepositoryWithProvider(&fakePoolProvider{pool: pool})

	affected, err := repo.FailStaleActivePublications(context.Background(), library.StalePublicationThreshold)
	if err != nil {
		t.Fatalf("FailStaleActivePublications returned unexpected error: %v", err)
	}
	if affected != 2 {
		t.Fatalf("expected 2 affected stale rows, got %d", affected)
	}

	if len(pool.recordedUpdates) != 1 {
		t.Fatalf("expected exactly 1 SQL update call, got %d", len(pool.recordedUpdates))
	}
	upd := pool.recordedUpdates[0]
	if !strings.Contains(upd.sql, "WHERE status IN ('queued', 'processing')") ||
		!strings.Contains(upd.sql, "updated_at < NOW() - ($3::bigint * INTERVAL '1 second')") {
		t.Fatalf("unexpected stale cleanup SQL: %s", upd.sql)
	}
	if upd.params[0] != "INTERRUPTED" {
		t.Fatalf("expected error_code param INTERRUPTED, got %v", upd.params[0])
	}
	if upd.params[1] != "Proses terhenti sebelum selesai. Cek Instagram sebelum mengunggah ulang." {
		t.Fatalf("expected exact error_message param, got %v", upd.params[1])
	}
	if upd.params[2] != int64(900) {
		t.Fatalf("expected threshold seconds 900, got %v", upd.params[2])
	}

	// Verify row-level state transitions
	byID := make(map[string]storedPublicationRow, len(pool.publications))
	for _, row := range pool.publications {
		byID[row.id] = row
	}
	for _, id := range []string{"pub-stale-queued", "pub-stale-processing"} {
		row := byID[id]
		if row.status != library.PublicationStatusFailed {
			t.Fatalf("expected %s to become failed, got %s", id, row.status)
		}
		if row.errorCode == nil || *row.errorCode != "INTERRUPTED" {
			t.Fatalf("expected %s error_code=INTERRUPTED, got %v", id, row.errorCode)
		}
		if row.errorMessage == nil || *row.errorMessage != "Proses terhenti sebelum selesai. Cek Instagram sebelum mengunggah ulang." {
			t.Fatalf("expected %s exact error_message, got %v", id, row.errorMessage)
		}
	}
	if byID["pub-fresh-processing"].status != library.PublicationStatusProcessing {
		t.Fatalf("expected fresh processing row to stay processing, got %s", byID["pub-fresh-processing"].status)
	}
	if byID["pub-old-published"].status != library.PublicationStatusPublished {
		t.Fatalf("expected published row to stay published, got %s", byID["pub-old-published"].status)
	}
	oldFailed := byID["pub-old-failed"]
	if oldFailed.status != library.PublicationStatusFailed || oldFailed.errorCode == nil || *oldFailed.errorCode != "OLD_ERR" {
		t.Fatalf("expected previously failed row to remain untouched, got %+v", oldFailed)
	}
}
