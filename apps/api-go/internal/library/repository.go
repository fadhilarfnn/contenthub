// ============================================================
// File      : repository.go
// Proyek    : ContentHub (apps/api-go/internal/library)
// Deskripsi : Repository PostgreSQL terparameterisasi 100% sesuai kontrak OpenAPI v1.2.0
//             dengan optimistic locking berbasis version & current_validation_run_id
// ============================================================

package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SQLRow interface {
	Scan(dest ...any) error
}

type SQLRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type SQLTx interface {
	QueryRow(ctx context.Context, sql string, args ...any) SQLRow
	Exec(ctx context.Context, sql string, args ...any) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type SQLPool interface {
	Query(ctx context.Context, sql string, args ...any) (SQLRows, error)
	QueryRow(ctx context.Context, sql string, args ...any) SQLRow
	Begin(ctx context.Context) (SQLTx, error)
}

type PoolProvider interface {
	Ping(ctx context.Context) error
	GetReadyPool(ctx context.Context) (SQLPool, error)
}

type dbManagerProvider struct {
	manager *db.Manager
}

func (p *dbManagerProvider) Ping(ctx context.Context) error {
	return p.manager.Ping(ctx)
}

func (p *dbManagerProvider) GetReadyPool(ctx context.Context) (SQLPool, error) {
	pool, err := p.manager.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}
	return &pgxPoolAdapter{pool: pool}, nil
}

type pgxPoolAdapter struct {
	pool *pgxpool.Pool
}

func (a *pgxPoolAdapter) Query(ctx context.Context, sql string, args ...any) (SQLRows, error) {
	return a.pool.Query(ctx, sql, args...)
}

func (a *pgxPoolAdapter) QueryRow(ctx context.Context, sql string, args ...any) SQLRow {
	return a.pool.QueryRow(ctx, sql, args...)
}

func (a *pgxPoolAdapter) Begin(ctx context.Context) (SQLTx, error) {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &pgxTxAdapter{tx: tx}, nil
}

type pgxTxAdapter struct {
	tx pgx.Tx
}

func (a *pgxTxAdapter) QueryRow(ctx context.Context, sql string, args ...any) SQLRow {
	return a.tx.QueryRow(ctx, sql, args...)
}

func (a *pgxTxAdapter) Exec(ctx context.Context, sql string, args ...any) error {
	_, err := a.tx.Exec(ctx, sql, args...)
	return err
}

func (a *pgxTxAdapter) Commit(ctx context.Context) error {
	return a.tx.Commit(ctx)
}

func (a *pgxTxAdapter) Rollback(ctx context.Context) error {
	return a.tx.Rollback(ctx)
}

type Repository struct {
	provider PoolProvider
}

func NewRepository(manager *db.Manager) *Repository {
	return &Repository{provider: &dbManagerProvider{manager: manager}}
}

func NewRepositoryWithProvider(provider PoolProvider) *Repository {
	return &Repository{provider: provider}
}

func (r *Repository) Ping(ctx context.Context) error {
	return r.provider.Ping(ctx)
}

func (r *Repository) ListSeries(ctx context.Context, workspaceID string) ([]Series, error) {
	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}
	const query = `
		SELECT id::text, workspace_id::text, name, COALESCE(description, '') AS description, drive_folder_id, created_at
		FROM series
		WHERE workspace_id = $1::uuid
		ORDER BY created_at DESC
	`
	rows, err := pool.Query(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("library.ListSeries: %w", err)
	}
	defer rows.Close()

	items := make([]Series, 0)
	for rows.Next() {
		var s Series
		if err := rows.Scan(&s.ID, &s.WorkspaceID, &s.Name, &s.Description, &s.DriveFolderID, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("library.ListSeries.Scan: %w", err)
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListSeries.Rows: %w", err)
	}
	return items, nil
}

func (r *Repository) CreateSeries(ctx context.Context, input CreateSeriesInput) (Series, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) < 2 || len(name) > 150 {
		return Series{}, fmt.Errorf("%w: nama seri harus 2–150 karakter", ErrInvalidInput)
	}
	wsID, err := ResolveWorkspaceID(input.WorkspaceID)
	if err != nil {
		return Series{}, fmt.Errorf("%w: workspace_id tidak valid", ErrInvalidInput)
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return Series{}, err
	}

	const query = `
		INSERT INTO series (workspace_id, name, description)
		VALUES ($1::uuid, $2, NULLIF($3, ''))
		RETURNING id::text, workspace_id::text, name, COALESCE(description, '') AS description, drive_folder_id, created_at
	`
	var created Series
	err = pool.QueryRow(ctx, query, wsID, name, strings.TrimSpace(input.Description)).
		Scan(&created.ID, &created.WorkspaceID, &created.Name, &created.Description, &created.DriveFolderID, &created.CreatedAt)
	if err != nil {
		return Series{}, fmt.Errorf("library.CreateSeries: %w", err)
	}
	return created, nil
}

func (r *Repository) ListContents(
	ctx context.Context,
	workspaceID string,
	seriesID string,
	status string,
) ([]MasterContent, error) {
	var seriesArg *string
	if strings.TrimSpace(seriesID) != "" {
		if !IsValidUUID(seriesID) {
			return nil, fmt.Errorf("%w: series_id tidak valid", ErrInvalidInput)
		}
		trimmed := strings.TrimSpace(seriesID)
		seriesArg = &trimmed
	}

	var statusArg *string
	if strings.TrimSpace(status) != "" {
		validStatus, err := ValidateStatus(status)
		if err != nil {
			return nil, fmt.Errorf("%w: status konten tidak valid", ErrInvalidInput)
		}
		statusArg = &validStatus
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}

	const query = `
		SELECT
			mc.id::text,
			mc.workspace_id::text,
			mc.series_id::text,
			s.name AS series_name,
			mc.parent_content_id::text,
			mc.title,
			mc.content_type,
			mc.hook_type,
			mc.script_dsl,
			mc.status::text AS status,
			mc.version,
			mc.drive_folder_id,
			vr.score AS latest_validation_score,
			vr.passed AS latest_validation_passed,
			mc.created_at,
			mc.updated_at
		FROM master_contents mc
		LEFT JOIN series s ON s.id = mc.series_id
		LEFT JOIN validation_runs vr ON vr.id = mc.current_validation_run_id
		WHERE mc.workspace_id = $1::uuid
		  AND ($2::uuid IS NULL OR mc.series_id = $2::uuid)
		  AND ($3::text IS NULL OR mc.status::text = $3::text)
		ORDER BY mc.updated_at DESC
	`

	rows, err := pool.Query(ctx, query, workspaceID, seriesArg, statusArg)
	if err != nil {
		return nil, fmt.Errorf("library.ListContents: %w", err)
	}
	defer rows.Close()

	items := make([]MasterContent, 0)
	for rows.Next() {
		item, err := scanMasterContent(rows)
		if err != nil {
			return nil, fmt.Errorf("library.ListContents.Scan: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListContents.Rows: %w", err)
	}
	return items, nil
}

func (r *Repository) GetContent(ctx context.Context, id string) (MasterContent, error) {
	if !IsValidUUID(id) {
		return MasterContent{}, fmt.Errorf("%w: id konten tidak valid", ErrInvalidInput)
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return MasterContent{}, err
	}

	const query = `
		SELECT
			mc.id::text,
			mc.workspace_id::text,
			mc.series_id::text,
			s.name AS series_name,
			mc.parent_content_id::text,
			mc.title,
			mc.content_type,
			mc.hook_type,
			mc.script_dsl,
			mc.status::text AS status,
			mc.version,
			mc.drive_folder_id,
			vr.score AS latest_validation_score,
			vr.passed AS latest_validation_passed,
			mc.created_at,
			mc.updated_at
		FROM master_contents mc
		LEFT JOIN series s ON s.id = mc.series_id
		LEFT JOIN validation_runs vr ON vr.id = mc.current_validation_run_id
		WHERE mc.id = $1::uuid
	`

	item, err := scanMasterContent(pool.QueryRow(ctx, query, strings.TrimSpace(id)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MasterContent{}, ErrNotFound
		}
		return MasterContent{}, fmt.Errorf("library.GetContent: %w", err)
	}
	return item, nil
}

func (r *Repository) CreateContent(ctx context.Context, input CreateContentInput) (MasterContent, error) {
	title := strings.TrimSpace(input.Title)
	if len(title) < 3 || len(title) > 200 {
		return MasterContent{}, fmt.Errorf("%w: judul konten harus 3–200 karakter", ErrInvalidInput)
	}

	wsID, err := ResolveWorkspaceID(input.WorkspaceID)
	if err != nil {
		return MasterContent{}, fmt.Errorf("%w: workspace_id tidak valid", ErrInvalidInput)
	}

	contentType, err := ValidateContentType(input.ContentType)
	if err != nil {
		return MasterContent{}, fmt.Errorf("%w: content_type harus education, general, atau viral", ErrInvalidInput)
	}

	var seriesID *string
	if input.SeriesID != nil && strings.TrimSpace(*input.SeriesID) != "" {
		trimmed := strings.TrimSpace(*input.SeriesID)
		if !IsValidUUID(trimmed) {
			return MasterContent{}, fmt.Errorf("%w: series_id tidak valid", ErrInvalidInput)
		}
		seriesID = &trimmed
	}

	var parentID *string
	if input.ParentContentID != nil && strings.TrimSpace(*input.ParentContentID) != "" {
		trimmed := strings.TrimSpace(*input.ParentContentID)
		if !IsValidUUID(trimmed) {
			return MasterContent{}, fmt.Errorf("%w: parent_content_id tidak valid", ErrInvalidInput)
		}
		parentID = &trimmed
	}

	var hookType *string
	if input.HookType != nil && strings.TrimSpace(*input.HookType) != "" {
		trimmed := strings.TrimSpace(*input.HookType)
		hookType = &trimmed
	}

	initialStatus := "idea"
	if strings.TrimSpace(input.ScriptDSL) != "" {
		initialStatus = "drafting_dsl"
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return MasterContent{}, err
	}

	const query = `
		INSERT INTO master_contents (
			workspace_id, series_id, parent_content_id, title, content_type, hook_type, script_dsl, status
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::content_status)
		RETURNING id::text
	`
	var createdID string
	err = pool.QueryRow(
		ctx,
		query,
		wsID,
		seriesID,
		parentID,
		title,
		contentType,
		hookType,
		input.ScriptDSL,
		initialStatus,
	).Scan(&createdID)
	if err != nil {
		return MasterContent{}, fmt.Errorf("library.CreateContent: %w", err)
	}

	return r.GetContent(ctx, createdID)
}

func (r *Repository) UpdateContent(ctx context.Context, id string, input UpdateContentInput) (MasterContent, error) {
	if err := ValidateVersionNumber(input.Version); err != nil {
		return MasterContent{}, err
	}

	current, err := r.GetContent(ctx, id)
	if err != nil {
		return MasterContent{}, err
	}

	title := current.Title
	if input.Title != nil {
		trimmed := strings.TrimSpace(*input.Title)
		if len(trimmed) < 3 || len(trimmed) > 200 {
			return MasterContent{}, fmt.Errorf("%w: judul konten harus 3–200 karakter", ErrInvalidInput)
		}
		title = trimmed
	}

	contentType := current.ContentType
	if input.ContentType != nil {
		validated, err := ValidateContentType(*input.ContentType)
		if err != nil {
			return MasterContent{}, fmt.Errorf("%w: content_type tidak valid", ErrInvalidInput)
		}
		contentType = validated
	}

	seriesID := current.SeriesID
	if input.HasSeriesID {
		if input.SeriesID == nil || strings.TrimSpace(*input.SeriesID) == "" {
			seriesID = nil
		} else {
			trimmed := strings.TrimSpace(*input.SeriesID)
			if !IsValidUUID(trimmed) {
				return MasterContent{}, fmt.Errorf("%w: series_id tidak valid", ErrInvalidInput)
			}
			seriesID = &trimmed
		}
	}

	hookType := current.HookType
	if input.HasHookType {
		if input.HookType == nil || strings.TrimSpace(*input.HookType) == "" {
			hookType = nil
		} else {
			trimmed := strings.TrimSpace(*input.HookType)
			hookType = &trimmed
		}
	}

	scriptDSL := current.ScriptDSL
	if input.ScriptDSL != nil {
		scriptDSL = *input.ScriptDSL
	}

	validationInputsChanged := scriptDSL != current.ScriptDSL || contentType != current.ContentType

	status := current.Status
	if input.Status != nil {
		validated, err := ValidateStatus(*input.Status)
		if err != nil {
			return MasterContent{}, fmt.Errorf("%w: status konten tidak valid", ErrInvalidInput)
		}
		status = validated
	} else if validationInputsChanged && status == "validation_passed" {
		status = "drafting_dsl"
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return MasterContent{}, err
	}

	const query = `
		UPDATE master_contents
		SET series_id = $2::uuid,
		    title = $3,
		    content_type = $4,
		    hook_type = $5,
		    script_dsl = $6,
		    status = $7::content_status,
		    current_validation_run_id = CASE WHEN $8::boolean THEN NULL ELSE current_validation_run_id END,
		    version = version + 1,
		    updated_at = NOW()
		WHERE id = $1::uuid
		  AND version = $9::integer
		RETURNING id::text
	`
	var updatedID string
	err = pool.QueryRow(
		ctx,
		query,
		strings.TrimSpace(id),
		seriesID,
		title,
		contentType,
		hookType,
		scriptDSL,
		status,
		validationInputsChanged,
		input.Version,
	).Scan(&updatedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MasterContent{}, ErrConflict
		}
		return MasterContent{}, fmt.Errorf("library.UpdateContent: %w", err)
	}
	return r.GetContent(ctx, id)
}

func (r *Repository) SaveValidationRun(
	ctx context.Context,
	contentID string,
	input SaveValidationInput,
	expectedVersion int,
) (ValidationRunResult, error) {
	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return ValidationRunResult{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return ValidationRunResult{}, fmt.Errorf("library.SaveValidationRun.Begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const insertRun = `
		INSERT INTO validation_runs (master_content_id, validator_type, ruleset_version, score, passed)
		VALUES ($1::uuid, 'dsl', $2, $3, $4)
		RETURNING id::text, created_at
	`
	result := ValidationRunResult{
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
	}
	if result.Issues == nil {
		result.Issues = []ValidationIssue{}
	}

	if err := tx.QueryRow(ctx, insertRun, contentID, input.RulesetVersion, input.Score, input.Passed).
		Scan(&result.ID, &result.CreatedAt); err != nil {
		return ValidationRunResult{}, fmt.Errorf("library.SaveValidationRun.InsertRun: %w", err)
	}

	const insertIssue = `
		INSERT INTO validation_issues (
			validation_run_id, rule_id, rule_name, severity, verification_status,
			line_start, line_end, message, measured_detail, citation, reference_path
		)
		VALUES ($1::uuid, $2, $3, $4::validation_severity, $5, $6, $7, $8, $9, $10, $11)
	`
	for _, issue := range result.Issues {
		verificationStatus := issue.VerificationStatus
		if verificationStatus == "" {
			verificationStatus = "Verified"
		}
		if err := tx.Exec(
			ctx,
			insertIssue,
			result.ID,
			issue.RuleID,
			issue.RuleName,
			issue.Severity,
			verificationStatus,
			issue.LineStart,
			issue.LineEnd,
			issue.Message,
			issue.MeasuredDetail,
			issue.Citation,
			issue.ReferencePath,
		); err != nil {
			return ValidationRunResult{}, fmt.Errorf("library.SaveValidationRun.InsertIssue: %w", err)
		}
	}

	nextStatus := "drafting_dsl"
	if input.Passed {
		nextStatus = "validation_passed"
	}
	const updateMaster = `
		UPDATE master_contents
		SET status = $2::content_status,
		    current_validation_run_id = $3::uuid,
		    updated_at = NOW()
		WHERE id = $1::uuid
		  AND version = $4::integer
		RETURNING id::text
	`
	var updatedID string
	if err := tx.QueryRow(ctx, updateMaster, contentID, nextStatus, result.ID, expectedVersion).Scan(&updatedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ValidationRunResult{}, ErrConflict
		}
		return ValidationRunResult{}, fmt.Errorf("library.SaveValidationRun.UpdateStatus: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ValidationRunResult{}, fmt.Errorf("library.SaveValidationRun.Commit: %w", err)
	}

	return result, nil
}

func (r *Repository) ListValidationRuns(ctx context.Context, contentID string) ([]ValidationRunResult, error) {
	if !IsValidUUID(contentID) {
		return nil, fmt.Errorf("%w: id konten tidak valid", ErrInvalidInput)
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}

	const runQuery = `
		SELECT id::text, master_content_id::text, validator_type, ruleset_version, score, passed, created_at
		FROM validation_runs
		WHERE master_content_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 20
	`
	rows, err := pool.Query(ctx, runQuery, strings.TrimSpace(contentID))
	if err != nil {
		return nil, fmt.Errorf("library.ListValidationRuns: %w", err)
	}
	defer rows.Close()

	runs := make([]ValidationRunResult, 0)
	runIndex := make(map[string]int)
	runIDs := make([]string, 0)

	for rows.Next() {
		var run ValidationRunResult
		if err := rows.Scan(
			&run.ID,
			&run.MasterContentID,
			&run.ValidatorType,
			&run.RulesetVersion,
			&run.Score,
			&run.Passed,
			&run.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("library.ListValidationRuns.Scan: %w", err)
		}
		run.Issues = []ValidationIssue{}
		runIndex[run.ID] = len(runs)
		runIDs = append(runIDs, run.ID)
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListValidationRuns.Rows: %w", err)
	}
	if len(runIDs) == 0 {
		return runs, nil
	}

	const issuesQuery = `
		SELECT
			validation_run_id::text,
			rule_id,
			COALESCE(rule_name, ''),
			severity::text,
			COALESCE(verification_status, 'Verified'),
			line_start,
			line_end,
			message,
			measured_detail,
			citation,
			reference_path
		FROM validation_issues
		WHERE validation_run_id = ANY($1::uuid[])
		ORDER BY id ASC
	`
	issueRows, err := pool.Query(ctx, issuesQuery, runIDs)
	if err != nil {
		return nil, fmt.Errorf("library.ListValidationRuns.Issues: %w", err)
	}
	defer issueRows.Close()

	for issueRows.Next() {
		var runID string
		var issue ValidationIssue
		if err := issueRows.Scan(
			&runID,
			&issue.RuleID,
			&issue.RuleName,
			&issue.Severity,
			&issue.VerificationStatus,
			&issue.LineStart,
			&issue.LineEnd,
			&issue.Message,
			&issue.MeasuredDetail,
			&issue.Citation,
			&issue.ReferencePath,
		); err != nil {
			return nil, fmt.Errorf("library.ListValidationRuns.Issues.Scan: %w", err)
		}
		if idx, ok := runIndex[runID]; ok {
			runs[idx].Issues = append(runs[idx].Issues, issue)
			if issue.Severity == "HARD_RULE" {
				runs[idx].HardFailureCount++
			} else {
				runs[idx].GuidelineCount++
			}
		}
	}
	if err := issueRows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListValidationRuns.Issues.Rows: %w", err)
	}

	return runs, nil
}

func (r *Repository) ListContentAssets(ctx context.Context, contentID string) ([]DriveAsset, error) {
	if _, err := r.GetContent(ctx, contentID); err != nil {
		return nil, err
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}

	const query = `
		SELECT
			id::text,
			master_content_id::text,
			drive_file_id,
			file_name,
			asset_role,
			mime_type,
			file_size_bytes,
			thumbnail_url,
			last_synced_at
		FROM drive_assets
		WHERE master_content_id = $1::uuid
		ORDER BY last_synced_at DESC
	`
	rows, err := pool.Query(ctx, query, strings.TrimSpace(contentID))
	if err != nil {
		return nil, fmt.Errorf("library.ListContentAssets: %w", err)
	}
	defer rows.Close()

	assets := make([]DriveAsset, 0)
	for rows.Next() {
		var item DriveAsset
		if err := rows.Scan(
			&item.ID,
			&item.MasterContentID,
			&item.DriveFileID,
			&item.FileName,
			&item.AssetRole,
			&item.MimeType,
			&item.FileSizeBytes,
			&item.ThumbnailURL,
			&item.LastSyncedAt,
		); err != nil {
			return nil, fmt.Errorf("library.ListContentAssets.Scan: %w", err)
		}
		assets = append(assets, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListContentAssets.Rows: %w", err)
	}
	return assets, nil
}

func (r *Repository) LinkContentAsset(
	ctx context.Context,
	contentID string,
	input LinkDriveAssetInput,
	expectedVersion int,
) (LinkedDriveAssetResponse, error) {
	if !IsValidUUID(contentID) {
		return LinkedDriveAssetResponse{}, fmt.Errorf("%w: id konten tidak valid", ErrInvalidInput)
	}
	if err := ValidateVersionNumber(expectedVersion); err != nil {
		return LinkedDriveAssetResponse{}, err
	}
	role, err := ValidateAssetRole(input.AssetRole)
	if err != nil {
		return LinkedDriveAssetResponse{}, err
	}
	if strings.TrimSpace(input.DriveFileID) == "" || strings.TrimSpace(input.FileName) == "" {
		return LinkedDriveAssetResponse{}, fmt.Errorf("%w: metadata file Google Drive tidak lengkap", ErrInvalidInput)
	}

	if _, err := r.GetContent(ctx, contentID); err != nil {
		return LinkedDriveAssetResponse{}, err
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return LinkedDriveAssetResponse{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return LinkedDriveAssetResponse{}, fmt.Errorf("library.LinkContentAsset.Begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const updateVersionQuery = `
		UPDATE master_contents
		SET version = version + 1,
		    updated_at = NOW()
		WHERE id = $1::uuid
		  AND version = $2::integer
		RETURNING version
	`
	var newVersion int
	if err := tx.QueryRow(ctx, updateVersionQuery, strings.TrimSpace(contentID), expectedVersion).
		Scan(&newVersion); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LinkedDriveAssetResponse{}, ErrConflict
		}
		return LinkedDriveAssetResponse{}, fmt.Errorf("library.LinkContentAsset.UpdateVersion: %w", err)
	}

	mimeType := strings.TrimSpace(input.MimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	const upsertAssetQuery = `
		INSERT INTO drive_assets (
			master_content_id, drive_file_id, file_name, asset_role,
			mime_type, file_size_bytes, thumbnail_url, checksum_md5, last_synced_at
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (drive_file_id) DO UPDATE
		SET file_name = EXCLUDED.file_name,
		    asset_role = EXCLUDED.asset_role,
		    mime_type = EXCLUDED.mime_type,
		    file_size_bytes = EXCLUDED.file_size_bytes,
		    thumbnail_url = EXCLUDED.thumbnail_url,
		    checksum_md5 = EXCLUDED.checksum_md5,
		    last_synced_at = NOW()
		WHERE drive_assets.master_content_id = $1::uuid
		RETURNING id::text, master_content_id::text, drive_file_id, file_name,
		          asset_role, mime_type, file_size_bytes, thumbnail_url, last_synced_at
	`
	var asset DriveAsset
	if err := tx.QueryRow(
		ctx,
		upsertAssetQuery,
		strings.TrimSpace(contentID),
		strings.TrimSpace(input.DriveFileID),
		strings.TrimSpace(input.FileName),
		role,
		mimeType,
		input.FileSizeBytes,
		input.ThumbnailURL,
		input.ChecksumMD5,
	).Scan(
		&asset.ID,
		&asset.MasterContentID,
		&asset.DriveFileID,
		&asset.FileName,
		&asset.AssetRole,
		&asset.MimeType,
		&asset.FileSizeBytes,
		&asset.ThumbnailURL,
		&asset.LastSyncedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LinkedDriveAssetResponse{}, ErrAssetConflict
		}
		return LinkedDriveAssetResponse{}, fmt.Errorf("library.LinkContentAsset.Upsert: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return LinkedDriveAssetResponse{}, fmt.Errorf("library.LinkContentAsset.Commit: %w", err)
	}

	return LinkedDriveAssetResponse{
		DriveAsset:     asset,
		ContentVersion: newVersion,
	}, nil
}

func (r *Repository) GetDashboardSummary(ctx context.Context, workspaceID string) (DashboardSummary, error) {
	wsID, err := ResolveWorkspaceID(workspaceID)
	if err != nil {
		return DashboardSummary{}, err
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return DashboardSummary{}, err
	}

	// Satu query agregat CTE tunggal (tanpa N+1).
	// Skor validasi hanya diambil dari validation_runs yang dirujuk mc.current_validation_run_id
	// sehingga skor lama yang sudah tidak berlaku otomatis diabaikan.
	const query = `
		WITH video_counts AS (
			SELECT da.master_content_id, COUNT(*)::int AS video_asset_count
			FROM drive_assets da
			JOIN master_contents mc_filter ON mc_filter.id = da.master_content_id
			WHERE mc_filter.workspace_id = $1::uuid
			  AND LOWER(da.mime_type) LIKE 'video/%'
			GROUP BY da.master_content_id
		),
		content_enriched AS (
			SELECT
				mc.id,
				mc.series_id,
				s.name AS series_name,
				mc.title,
				mc.content_type,
				mc.updated_at,
				CASE WHEN vr.id IS NOT NULL THEN vr.score ELSE NULL END AS active_score,
				COALESCE(vc.video_asset_count, 0)::int AS video_asset_count,
				CASE
					WHEN vr.id IS NULL THEN 'draft'
					WHEN vr.passed = FALSE THEN 'perlu_perbaikan'
					WHEN COALESCE(vc.video_asset_count, 0) >= 1 THEN 'siap_unggah'
					ELSE 'tervalidasi'
				END AS derived_status
			FROM master_contents mc
			LEFT JOIN series s ON s.id = mc.series_id
			LEFT JOIN validation_runs vr ON vr.id = mc.current_validation_run_id
			LEFT JOIN video_counts vc ON vc.master_content_id = mc.id
			WHERE mc.workspace_id = $1::uuid
		),
		totals AS (
			SELECT
				COUNT(*)::int AS total_contents,
				COUNT(*) FILTER (WHERE derived_status = 'draft')::int AS draft_count,
				COUNT(*) FILTER (WHERE derived_status = 'perlu_perbaikan')::int AS perlu_perbaikan_count,
				COUNT(*) FILTER (WHERE derived_status = 'tervalidasi')::int AS tervalidasi_count,
				COUNT(*) FILTER (WHERE derived_status = 'siap_unggah')::int AS siap_unggah_count,
				COUNT(active_score)::int AS active_validated_count,
				CASE
					WHEN COUNT(active_score) > 0 THEN ROUND(AVG(active_score)::numeric, 1)::float8
					ELSE NULL
				END AS average_validation_score
			FROM content_enriched
		),
		series_rows AS (
			SELECT
				s.id::text AS series_id,
				s.name AS series_name,
				COUNT(ce.id)::int AS total_contents,
				COUNT(ce.id) FILTER (WHERE ce.derived_status = 'draft')::int AS draft_count,
				COUNT(ce.id) FILTER (WHERE ce.derived_status = 'perlu_perbaikan')::int AS perlu_perbaikan_count,
				COUNT(ce.id) FILTER (WHERE ce.derived_status = 'tervalidasi')::int AS tervalidasi_count,
				COUNT(ce.id) FILTER (WHERE ce.derived_status = 'siap_unggah')::int AS siap_unggah_count,
				0 AS sort_group
			FROM series s
			LEFT JOIN content_enriched ce ON ce.series_id = s.id
			WHERE s.workspace_id = $1::uuid
			GROUP BY s.id, s.name
			UNION ALL
			SELECT
				NULL::text AS series_id,
				'Tanpa Seri' AS series_name,
				COUNT(*)::int AS total_contents,
				COUNT(*) FILTER (WHERE derived_status = 'draft')::int AS draft_count,
				COUNT(*) FILTER (WHERE derived_status = 'perlu_perbaikan')::int AS perlu_perbaikan_count,
				COUNT(*) FILTER (WHERE derived_status = 'tervalidasi')::int AS tervalidasi_count,
				COUNT(*) FILTER (WHERE derived_status = 'siap_unggah')::int AS siap_unggah_count,
				1 AS sort_group
			FROM content_enriched
			WHERE series_id IS NULL
			HAVING COUNT(*) > 0
		),
		series_json AS (
			SELECT COALESCE(
				json_agg(
					json_build_object(
						'series_id', series_id,
						'series_name', series_name,
						'total_contents', total_contents,
						'status_counts', json_build_object(
							'draft', draft_count,
							'perlu_perbaikan', perlu_perbaikan_count,
							'tervalidasi', tervalidasi_count,
							'siap_unggah', siap_unggah_count
						)
					)
					ORDER BY sort_group ASC, total_contents DESC, series_name ASC
				),
				'[]'::json
			)::text AS payload
			FROM series_rows
		),
		recent_rows AS (
			SELECT
				id::text AS id,
				title,
				series_id::text AS series_id,
				series_name,
				content_type,
				derived_status,
				active_score AS latest_validation_score,
				video_asset_count,
				updated_at
			FROM content_enriched
			ORDER BY updated_at DESC, id DESC
			LIMIT 5
		),
		recent_json AS (
			SELECT COALESCE(
				json_agg(
					json_build_object(
						'id', id,
						'title', title,
						'series_id', series_id,
						'series_name', series_name,
						'content_type', content_type,
						'derived_status', derived_status,
						'latest_validation_score', latest_validation_score,
						'video_asset_count', video_asset_count,
						'updated_at', updated_at
					)
					ORDER BY updated_at DESC, id DESC
				),
				'[]'::json
			)::text AS payload
			FROM recent_rows
		)
		SELECT
			t.total_contents,
			t.draft_count,
			t.perlu_perbaikan_count,
			t.tervalidasi_count,
			t.siap_unggah_count,
			t.active_validated_count,
			t.average_validation_score,
			sj.payload,
			rj.payload
		FROM totals t
		CROSS JOIN series_json sj
		CROSS JOIN recent_json rj
	`

	summary := DashboardSummary{
		WorkspaceID:    wsID,
		BySeries:       []DashboardSeriesSummary{},
		RecentContents: []DashboardRecentContent{},
	}
	var seriesPayload string
	var recentPayload string

	if err := pool.QueryRow(ctx, query, wsID).Scan(
		&summary.TotalContents,
		&summary.StatusCounts.Draft,
		&summary.StatusCounts.PerluPerbaikan,
		&summary.StatusCounts.Tervalidasi,
		&summary.StatusCounts.SiapUnggah,
		&summary.ActiveValidatedCount,
		&summary.AverageValidationScore,
		&seriesPayload,
		&recentPayload,
	); err != nil {
		return DashboardSummary{}, fmt.Errorf("library.GetDashboardSummary: %w", err)
	}

	if strings.TrimSpace(seriesPayload) != "" {
		if err := json.Unmarshal([]byte(seriesPayload), &summary.BySeries); err != nil {
			return DashboardSummary{}, fmt.Errorf("library.GetDashboardSummary.DecodeSeries: %w", err)
		}
	}
	if summary.BySeries == nil {
		summary.BySeries = []DashboardSeriesSummary{}
	}

	if strings.TrimSpace(recentPayload) != "" {
		if err := json.Unmarshal([]byte(recentPayload), &summary.RecentContents); err != nil {
			return DashboardSummary{}, fmt.Errorf("library.GetDashboardSummary.DecodeRecent: %w", err)
		}
	}
	if summary.RecentContents == nil {
		summary.RecentContents = []DashboardRecentContent{}
	}

	return summary, nil
}

func (r *Repository) ListSocialAccounts(ctx context.Context) ([]SocialAccount, error) {
	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return nil, err
	}

	const query = `
		SELECT
			id::text,
			platform::text,
			external_account_id,
			COALESCE(NULLIF(display_name, ''), account_handle, external_account_id),
			status,
			created_at,
			updated_at
		FROM social_accounts
		ORDER BY created_at DESC, id DESC
	`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("library.ListSocialAccounts: %w", err)
	}
	defer rows.Close()

	items := make([]SocialAccount, 0)
	for rows.Next() {
		item, scanErr := scanSocialAccount(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("library.ListSocialAccounts.Scan: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("library.ListSocialAccounts.Rows: %w", err)
	}
	return items, nil
}

func (r *Repository) CreateSocialAccount(ctx context.Context, input CreateSocialAccountInput) (SocialAccount, error) {
	platform, err := ValidatePublicationPlatform(input.Platform)
	if err != nil {
		return SocialAccount{}, err
	}
	extID := strings.TrimSpace(input.ExternalAccountID)
	displayName := strings.TrimSpace(input.DisplayName)
	if extID == "" || displayName == "" || len(input.TokenCiphertext) == 0 || len(input.TokenNonce) == 0 {
		return SocialAccount{}, fmtInvalidInput("data akun sosial media tidak lengkap")
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return SocialAccount{}, err
	}

	const query = `
		INSERT INTO social_accounts (
			workspace_id,
			platform,
			account_handle,
			display_name,
			external_account_id,
			token_ciphertext,
			token_nonce,
			encrypted_access_token,
			status,
			is_active
		)
		VALUES (
			$1::uuid,
			$2::platform_type,
			LEFT($3::text, 120),
			$3::text,
			$4,
			$5,
			$6,
			NULL,
			'active',
			TRUE
		)
		RETURNING
			id::text,
			platform::text,
			external_account_id,
			COALESCE(NULLIF(display_name, ''), account_handle, external_account_id),
			status,
			created_at,
			updated_at
	`
	item, err := scanSocialAccount(pool.QueryRow(
		ctx,
		query,
		DefaultWorkspaceID,
		platform,
		displayName,
		extID,
		input.TokenCiphertext,
		input.TokenNonce,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return SocialAccount{}, ErrSocialAccountAlreadyExists
		}
		return SocialAccount{}, fmt.Errorf("library.CreateSocialAccount: %w", err)
	}
	return item, nil
}

func (r *Repository) DisableSocialAccount(ctx context.Context, id string) (SocialAccount, error) {
	if !IsValidUUID(id) {
		return SocialAccount{}, fmtInvalidInput("id akun sosial media tidak valid")
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return SocialAccount{}, err
	}

	const query = `
		UPDATE social_accounts
		SET
			status = 'disabled',
			is_active = FALSE,
			token_ciphertext = NULL,
			token_nonce = NULL,
			encrypted_access_token = NULL,
			updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING
			id::text,
			platform::text,
			external_account_id,
			COALESCE(NULLIF(display_name, ''), account_handle, external_account_id),
			status,
			created_at,
			updated_at
	`
	item, err := scanSocialAccount(pool.QueryRow(ctx, query, strings.TrimSpace(id)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SocialAccount{}, ErrSocialAccountNotFound
		}
		return SocialAccount{}, fmt.Errorf("library.DisableSocialAccount: %w", err)
	}
	return item, nil
}

func scanSocialAccount(scanner SQLRow) (SocialAccount, error) {
	var item SocialAccount
	err := scanner.Scan(
		&item.ID,
		&item.Platform,
		&item.ExternalAccountID,
		&item.DisplayName,
		&item.Status,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	return item, err
}

func (r *Repository) CreatePublication(
	ctx context.Context,
	contentID string,
	input CreatePublicationInput,
) (QueuedPublicationContext, error) {
	if !IsValidUUID(contentID) {
		return QueuedPublicationContext{}, fmtInvalidInput("id konten tidak valid")
	}
	if !IsValidUUID(input.AssetID) {
		return QueuedPublicationContext{}, fmtInvalidInput("asset_id harus berformat UUID yang valid")
	}
	if !IsValidUUID(input.AccountID) {
		return QueuedPublicationContext{}, fmtInvalidInput("account_id harus berformat UUID yang valid")
	}
	platform, err := ValidatePublicationPlatform(input.Platform)
	if err != nil {
		return QueuedPublicationContext{}, err
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return QueuedPublicationContext{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.Begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const contentStateQuery = `
		SELECT
			(vr.id IS NOT NULL) AS has_active_validation,
			COALESCE(vr.passed, FALSE) AS active_passed,
			(
				SELECT COUNT(*)::int
				FROM drive_assets da
				WHERE da.master_content_id = mc.id
				  AND LOWER(da.mime_type) LIKE 'video/%'
			) AS video_asset_count
		FROM master_contents mc
		LEFT JOIN validation_runs vr ON vr.id = mc.current_validation_run_id
		WHERE mc.id = $1::uuid
	`
	var hasActiveValidation bool
	var activePassed bool
	var videoAssetCount int
	if err := tx.QueryRow(ctx, contentStateQuery, strings.TrimSpace(contentID)).Scan(
		&hasActiveValidation,
		&activePassed,
		&videoAssetCount,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QueuedPublicationContext{}, ErrNotFound
		}
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.CheckContent: %w", err)
	}

	if DeriveContentProgressStatus(hasActiveValidation, activePassed, videoAssetCount) != StatusSiapUnggah {
		return QueuedPublicationContext{}, ErrContentNotReadyToPublish
	}

	const assetQuery = `
		SELECT drive_file_id, mime_type, file_size_bytes
		FROM drive_assets
		WHERE id = $1::uuid
		  AND master_content_id = $2::uuid
	`
	var driveFileID string
	var mimeType string
	var fileSizeBytes *int64
	if err := tx.QueryRow(ctx, assetQuery, strings.TrimSpace(input.AssetID), strings.TrimSpace(contentID)).Scan(
		&driveFileID,
		&mimeType,
		&fileSizeBytes,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QueuedPublicationContext{}, ErrAssetNotFound
		}
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.CheckAsset: %w", err)
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "video/") {
		return QueuedPublicationContext{}, ErrAssetNotVideo
	}

	const accountQuery = `
		SELECT external_account_id, status, token_ciphertext, token_nonce
		FROM social_accounts
		WHERE id = $1::uuid
		  AND platform = $2::platform_type
	`
	var externalAccountID string
	var accountStatus string
	var tokenCiphertext []byte
	var tokenNonce []byte
	if err := tx.QueryRow(ctx, accountQuery, strings.TrimSpace(input.AccountID), platform).Scan(
		&externalAccountID,
		&accountStatus,
		&tokenCiphertext,
		&tokenNonce,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QueuedPublicationContext{}, ErrSocialAccountNotFound
		}
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.CheckAccount: %w", err)
	}
	if accountStatus != SocialAccountStatusActive || len(tokenCiphertext) == 0 || len(tokenNonce) == 0 {
		return QueuedPublicationContext{}, ErrSocialAccountDisabled
	}

	const insertQuery = `
		INSERT INTO publications (master_content_id, drive_asset_id, social_account_id, platform, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'queued')
		RETURNING
			id::text,
			master_content_id::text,
			drive_asset_id::text,
			social_account_id::text,
			platform,
			status,
			container_id,
			media_id,
			error_code,
			error_message,
			created_at,
			updated_at
	`
	pub, err := scanPublication(tx.QueryRow(
		ctx,
		insertQuery,
		strings.TrimSpace(contentID),
		strings.TrimSpace(input.AssetID),
		strings.TrimSpace(input.AccountID),
		platform,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return QueuedPublicationContext{}, ErrPublicationActiveConflict
		}
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.Insert: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return QueuedPublicationContext{}, fmt.Errorf("library.CreatePublication.Commit: %w", err)
	}

	return QueuedPublicationContext{
		Publication:       pub,
		DriveFileID:       driveFileID,
		FileSizeBytes:     fileSizeBytes,
		MimeType:          mimeType,
		ExternalAccountID: externalAccountID,
		TokenCiphertext:   tokenCiphertext,
		TokenNonce:        tokenNonce,
	}, nil
}

func (r *Repository) GetPublication(ctx context.Context, id string) (Publication, error) {
	if !IsValidUUID(id) {
		return Publication{}, fmtInvalidInput("id publikasi tidak valid")
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return Publication{}, err
	}

	const query = `
		SELECT
			id::text,
			master_content_id::text,
			drive_asset_id::text,
			social_account_id::text,
			platform,
			status,
			container_id,
			media_id,
			error_code,
			error_message,
			created_at,
			updated_at
		FROM publications
		WHERE id = $1::uuid
	`
	pub, err := scanPublication(pool.QueryRow(ctx, query, strings.TrimSpace(id)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Publication{}, ErrPublicationNotFound
		}
		return Publication{}, fmt.Errorf("library.GetPublication: %w", err)
	}
	return pub, nil
}

func (r *Repository) UpdatePublicationStatus(ctx context.Context, id string, input UpdatePublicationStatusInput) error {
	if !IsValidUUID(id) {
		return fmtInvalidInput("id publikasi tidak valid")
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return err
	}

	const query = `
		UPDATE publications
		SET
			status = $2,
			container_id = COALESCE($3, container_id),
			media_id = COALESCE($4, media_id),
			error_code = $5,
			error_message = $6,
			updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text
	`
	var updatedID string
	if err := pool.QueryRow(
		ctx,
		query,
		strings.TrimSpace(id),
		input.Status,
		input.ContainerID,
		input.MediaID,
		input.ErrorCode,
		input.ErrorMessage,
	).Scan(&updatedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPublicationNotFound
		}
		return fmt.Errorf("library.UpdatePublicationStatus: %w", err)
	}
	return nil
}

// FailStaleActivePublications mengubah baris publications berstatus queued/processing
// yang updated_at-nya lebih tua dari olderThan menjadi failed dengan error_code INTERRUPTED.
func (r *Repository) FailStaleActivePublications(ctx context.Context, olderThan time.Duration) (int, error) {
	if olderThan <= 0 {
		olderThan = StalePublicationThreshold
	}

	pool, err := r.provider.GetReadyPool(ctx)
	if err != nil {
		return 0, err
	}

	const query = `
		WITH updated AS (
			UPDATE publications
			SET
				status = 'failed',
				error_code = $1,
				error_message = $2,
				updated_at = NOW()
			WHERE status IN ('queued', 'processing')
			  AND updated_at < NOW() - ($3::bigint * INTERVAL '1 second')
			RETURNING id
		)
		SELECT COUNT(*)::int FROM updated
	`
	var affected int
	if err := pool.QueryRow(
		ctx,
		query,
		PublicationErrorCodeInterrupted,
		PublicationErrorMsgInterrupted,
		int64(olderThan.Seconds()),
	).Scan(&affected); err != nil {
		return 0, fmt.Errorf("library.FailStaleActivePublications: %w", err)
	}
	return affected, nil
}

func scanPublication(scanner SQLRow) (Publication, error) {
	var item Publication
	err := scanner.Scan(
		&item.ID,
		&item.MasterContentID,
		&item.DriveAssetID,
		&item.SocialAccountID,
		&item.Platform,
		&item.Status,
		&item.ContainerID,
		&item.MediaID,
		&item.ErrorCode,
		&item.ErrorMessage,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	return item, err
}

func scanMasterContent(scanner SQLRow) (MasterContent, error) {
	var item MasterContent
	err := scanner.Scan(
		&item.ID,
		&item.WorkspaceID,
		&item.SeriesID,
		&item.SeriesName,
		&item.ParentContentID,
		&item.Title,
		&item.ContentType,
		&item.HookType,
		&item.ScriptDSL,
		&item.Status,
		&item.Version,
		&item.DriveFolderID,
		&item.LatestValidationScore,
		&item.LatestValidationPassed,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	return item, err
}
