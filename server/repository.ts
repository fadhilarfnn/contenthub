/* ============================================================
 * File      : repository.ts
 * Proyek    : ContentHub (server)
 * Deskripsi : Repository PostgreSQL terparameterisasi 100% sesuai kontrak OpenAPI v1.1.0
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import type {
  ContentSeries,
  ContentStatus,
  MasterContent,
  ValidationIssue,
  ValidationRunResult,
} from '../apps/web/src/lib/api/openapi.types.ts';
import type { DatabaseManager } from './db.ts';
import type { ServerValidationReport } from './dslWasm.ts';
import {
  ConflictError,
  InvalidInputError,
  NotFoundError,
  isValidUuid,
  validateStatus,
  type ContentType,
  type CreateContentInput,
  type CreateSeriesInput,
  type UpdateContentInput,
} from './validation.ts';

export interface LibraryRepository {
  ping(): Promise<void>;
  listSeries(workspaceId: string): Promise<ContentSeries[]>;
  createSeries(input: CreateSeriesInput): Promise<ContentSeries>;
  listContents(
    workspaceId: string,
    seriesId?: string,
    status?: string
  ): Promise<MasterContent[]>;
  getContent(id: string): Promise<MasterContent>;
  createContent(input: CreateContentInput): Promise<MasterContent>;
  updateContent(id: string, input: UpdateContentInput): Promise<MasterContent>;
  saveValidationRun(
    contentId: string,
    report: ServerValidationReport,
    expectedVersion: number
  ): Promise<ValidationRunResult>;
  listValidationRuns(contentId: string): Promise<ValidationRunResult[]>;
}

interface SeriesRow {
  id: string;
  workspace_id: string;
  name: string;
  description: string;
  drive_folder_id: string | null;
  created_at: Date | string;
}

interface MasterContentRow {
  id: string;
  workspace_id: string;
  series_id: string | null;
  series_name: string | null;
  parent_content_id: string | null;
  title: string;
  content_type: ContentType;
  hook_type: string | null;
  script_dsl: string;
  status: ContentStatus;
  version: number;
  drive_folder_id: string | null;
  latest_validation_score: number | null;
  latest_validation_passed: boolean | null;
  created_at: Date | string;
  updated_at: Date | string;
}

interface ValidationRunRow {
  id: string;
  master_content_id: string;
  validator_type: 'dsl' | 'ui_safe_zone';
  ruleset_version: string;
  score: number;
  passed: boolean;
  created_at: Date | string;
}

interface ValidationIssueRow {
  validation_run_id: string;
  rule_id: string;
  rule_name: string;
  severity: 'HARD_RULE' | 'GUIDELINE';
  verification_status: 'Verified' | '[UNVERIFIED]';
  line_start: number | null;
  line_end: number | null;
  message: string;
  measured_detail: string | null;
  citation: string;
  reference_path: string;
}

function toIsoString(value: Date | string): string {
  return value instanceof Date ? value.toISOString() : new Date(value).toISOString();
}

function mapSeriesRow(row: SeriesRow): ContentSeries {
  const item: ContentSeries = {
    id: row.id,
    workspace_id: row.workspace_id,
    name: row.name,
    created_at: toIsoString(row.created_at),
  };
  if (row.description) {
    item.description = row.description;
  }
  if (row.drive_folder_id) {
    item.drive_folder_id = row.drive_folder_id;
  }
  return item;
}

function mapMasterContentRow(row: MasterContentRow): MasterContent {
  const item: MasterContent = {
    id: row.id,
    workspace_id: row.workspace_id,
    series_id: row.series_id,
    parent_content_id: row.parent_content_id,
    title: row.title,
    content_type: row.content_type,
    hook_type: row.hook_type,
    script_dsl: row.script_dsl,
    status: row.status,
    version: Number(row.version),
    drive_folder_id: row.drive_folder_id,
    created_at: toIsoString(row.created_at),
    updated_at: toIsoString(row.updated_at),
  };
  if (row.series_name !== null) {
    item.series_name = row.series_name;
  }
  item.latest_validation_score =
    row.latest_validation_score !== null ? Number(row.latest_validation_score) : null;
  item.latest_validation_passed =
    row.latest_validation_passed !== null ? Boolean(row.latest_validation_passed) : null;
  return item;
}

export class PostgresLibraryRepository implements LibraryRepository {
  private readonly db: DatabaseManager;

  constructor(db: DatabaseManager) {
    this.db = db;
  }

  async ping(): Promise<void> {
    await this.db.ping();
  }

  async listSeries(workspaceId: string): Promise<ContentSeries[]> {
    const pool = await this.db.getReadyPool();
    const res = await pool.query<SeriesRow>(
      `
        SELECT id::text, workspace_id::text, name, COALESCE(description, '') AS description, drive_folder_id, created_at
        FROM series
        WHERE workspace_id = $1::uuid
        ORDER BY created_at DESC
      `,
      [workspaceId]
    );
    return res.rows.map(mapSeriesRow);
  }

  async createSeries(input: CreateSeriesInput): Promise<ContentSeries> {
    const pool = await this.db.getReadyPool();
    const res = await pool.query<SeriesRow>(
      `
        INSERT INTO series (workspace_id, name, description)
        VALUES ($1::uuid, $2, NULLIF($3, ''))
        RETURNING id::text, workspace_id::text, name, COALESCE(description, '') AS description, drive_folder_id, created_at
      `,
      [input.workspace_id, input.name, input.description]
    );
    return mapSeriesRow(res.rows[0]);
  }

  async listContents(
    workspaceId: string,
    seriesId?: string,
    status?: string
  ): Promise<MasterContent[]> {
    let seriesArg: string | null = null;
    if (seriesId && seriesId.trim()) {
      const trimmed = seriesId.trim();
      if (!isValidUuid(trimmed)) {
        throw new InvalidInputError('series_id tidak valid');
      }
      seriesArg = trimmed;
    }

    let statusArg: ContentStatus | null = null;
    if (status && status.trim()) {
      statusArg = validateStatus(status);
    }

    const pool = await this.db.getReadyPool();
    const res = await pool.query<MasterContentRow>(
      `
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
      `,
      [workspaceId, seriesArg, statusArg]
    );
    return res.rows.map(mapMasterContentRow);
  }

  async getContent(id: string): Promise<MasterContent> {
    if (!isValidUuid(id)) {
      throw new InvalidInputError('id konten tidak valid');
    }
    const pool = await this.db.getReadyPool();
    const res = await pool.query<MasterContentRow>(
      `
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
      `,
      [id.trim()]
    );
    if (res.rows.length === 0) {
      throw new NotFoundError('Naskah konten tidak ditemukan');
    }
    return mapMasterContentRow(res.rows[0]);
  }

  async createContent(input: CreateContentInput): Promise<MasterContent> {
    const initialStatus: ContentStatus =
      input.script_dsl.trim().length > 0 ? 'drafting_dsl' : 'idea';
    const pool = await this.db.getReadyPool();
    const res = await pool.query<{ id: string }>(
      `
        INSERT INTO master_contents (
          workspace_id, series_id, parent_content_id, title, content_type, hook_type, script_dsl, status
        )
        VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::content_status)
        RETURNING id::text
      `,
      [
        input.workspace_id,
        input.series_id,
        input.parent_content_id,
        input.title,
        input.content_type,
        input.hook_type,
        input.script_dsl,
        initialStatus,
      ]
    );
    return this.getContent(res.rows[0].id);
  }

  async updateContent(id: string, input: UpdateContentInput): Promise<MasterContent> {
    const current = await this.getContent(id);

    const seriesId = input.has_series_id ? input.series_id : current.series_id;
    const title = input.title ?? current.title;
    const contentType = input.content_type ?? current.content_type;
    const hookType = input.has_hook_type ? input.hook_type : current.hook_type;
    const scriptDsl = input.script_dsl ?? current.script_dsl;

    const validationInputsChanged =
      scriptDsl !== current.script_dsl || contentType !== current.content_type;

    let status: ContentStatus = current.status;
    if (input.status !== undefined) {
      status = input.status;
    } else if (validationInputsChanged && status === 'validation_passed') {
      status = 'drafting_dsl';
    }

    const pool = await this.db.getReadyPool();
    const updateRes = await pool.query<{ id: string }>(
      `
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
      `,
      [
        id.trim(),
        seriesId,
        title,
        contentType,
        hookType,
        scriptDsl,
        status,
        validationInputsChanged,
        input.version,
      ]
    );

    if (updateRes.rows.length === 0) {
      throw new ConflictError('Naskah ini sudah diubah orang lain');
    }

    return this.getContent(id);
  }

  async saveValidationRun(
    contentId: string,
    report: ServerValidationReport,
    expectedVersion: number
  ): Promise<ValidationRunResult> {
    const pool = await this.db.getReadyPool();
    const client = await pool.connect();

    try {
      await client.query('BEGIN');

      const runRes = await client.query<{ id: string; created_at: Date | string }>(
        `
          INSERT INTO validation_runs (master_content_id, validator_type, ruleset_version, score, passed)
          VALUES ($1::uuid, 'dsl', $2, $3, $4)
          RETURNING id::text, created_at
        `,
        [contentId, report.ruleset_version, report.score, report.passed]
      );

      const runId = runRes.rows[0].id;
      const createdAt = toIsoString(runRes.rows[0].created_at);

      for (const issue of report.issues) {
        await client.query(
          `
            INSERT INTO validation_issues (
              validation_run_id, rule_id, rule_name, severity, verification_status,
              line_start, line_end, message, measured_detail, citation, reference_path
            )
            VALUES ($1::uuid, $2, $3, $4::validation_severity, $5, $6, $7, $8, $9, $10, $11)
          `,
          [
            runId,
            issue.rule_id,
            issue.rule_name ?? '',
            issue.severity,
            issue.verification_status ?? 'Verified',
            issue.line_start ?? null,
            issue.line_end ?? null,
            issue.message,
            issue.measured_detail ?? null,
            issue.citation,
            issue.reference_path,
          ]
        );
      }

      const nextStatus: ContentStatus = report.passed ? 'validation_passed' : 'drafting_dsl';
      const updateRes = await client.query<{ id: string }>(
        `
          UPDATE master_contents
          SET status = $2::content_status,
              current_validation_run_id = $3::uuid,
              updated_at = NOW()
          WHERE id = $1::uuid
            AND version = $4::integer
          RETURNING id::text
        `,
        [contentId, nextStatus, runId, expectedVersion]
      );

      if (updateRes.rows.length === 0) {
        throw new ConflictError('Naskah ini sudah diubah orang lain');
      }

      await client.query('COMMIT');

      return {
        id: runId,
        master_content_id: contentId,
        validator_type: 'dsl',
        ruleset_version: report.ruleset_version,
        score: report.score,
        passed: report.passed,
        hard_failure_count: report.hard_failure_count,
        guideline_count: report.guideline_count,
        evaluated_rule_count: report.evaluated_rule_count,
        parse_diagnostics: report.parse_diagnostics,
        issues: report.issues,
        created_at: createdAt,
      };
    } catch (err) {
      await client.query('ROLLBACK');
      throw err;
    } finally {
      client.release();
    }
  }

  async listValidationRuns(contentId: string): Promise<ValidationRunResult[]> {
    if (!isValidUuid(contentId)) {
      throw new InvalidInputError('id konten tidak valid');
    }

    const pool = await this.db.getReadyPool();
    const runsRes = await pool.query<ValidationRunRow>(
      `
        SELECT id::text, master_content_id::text, validator_type, ruleset_version, score, passed, created_at
        FROM validation_runs
        WHERE master_content_id = $1::uuid
        ORDER BY created_at DESC
        LIMIT 20
      `,
      [contentId.trim()]
    );

    if (runsRes.rows.length === 0) {
      return [];
    }

    const runIds = runsRes.rows.map((row) => row.id);
    const runsById = new Map<string, ValidationRunResult>();
    const runs: ValidationRunResult[] = [];

    for (const row of runsRes.rows) {
      const run: ValidationRunResult = {
        id: row.id,
        master_content_id: row.master_content_id,
        validator_type: row.validator_type,
        ruleset_version: row.ruleset_version,
        score: Number(row.score),
        passed: Boolean(row.passed),
        hard_failure_count: 0,
        guideline_count: 0,
        issues: [],
        created_at: toIsoString(row.created_at),
      };
      runs.push(run);
      runsById.set(run.id, run);
    }

    const issuesRes = await pool.query<ValidationIssueRow>(
      `
        SELECT
          validation_run_id::text,
          rule_id,
          COALESCE(rule_name, '') AS rule_name,
          severity::text AS severity,
          COALESCE(verification_status, 'Verified') AS verification_status,
          line_start,
          line_end,
          message,
          measured_detail,
          citation,
          reference_path
        FROM validation_issues
        WHERE validation_run_id = ANY($1::uuid[])
        ORDER BY id ASC
      `,
      [runIds]
    );

    for (const row of issuesRes.rows) {
      const target = runsById.get(row.validation_run_id);
      if (!target) {
        continue;
      }
      const issue: ValidationIssue = {
        rule_id: row.rule_id,
        rule_name: row.rule_name || undefined,
        severity: row.severity,
        verification_status: row.verification_status,
        line_start: row.line_start,
        line_end: row.line_end,
        message: row.message,
        measured_detail: row.measured_detail,
        citation: row.citation,
        reference_path: row.reference_path,
      };
      target.issues.push(issue);
      if (issue.severity === 'HARD_RULE') {
        target.hard_failure_count = (target.hard_failure_count ?? 0) + 1;
      } else {
        target.guideline_count = (target.guideline_count ?? 0) + 1;
      }
    }

    return runs;
  }
}
