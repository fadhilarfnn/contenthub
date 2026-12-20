/* ============================================================
 * File      : openapi.types.ts
 * Proyek    : ContentHub (apps/web/src/lib/api)
 * Deskripsi : Tipe TypeScript hasil turunan langsung dari contracts/openapi.yaml (Single Source of Truth)
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

export type PlatformType = 'youtube' | 'instagram' | 'tiktok' | 'linkedin' | 'x' | 'threads';

export interface AuthConfigResponse {
  configured: boolean;
  google_client_id: string | null;
}

export interface GoogleSignInRequest {
  credential: string;
}

export interface AuthUser {
  email: string;
  name?: string;
  picture?: string;
}

export interface AuthSessionResponse {
  authenticated: boolean;
  user: AuthUser | null;
  csrf_token: string | null;
}

export type OAuthProvider = 'google_drive' | 'youtube' | 'instagram' | 'tiktok';

export type ContentStatus =
  | 'idea'
  | 'drafting_dsl'
  | 'validation_passed'
  | 'production'
  | 'ui_check'
  | 'scheduled'
  | 'published'
  | 'analyzed'
  | 'failed';

export type ValidationSeverity = 'HARD_RULE' | 'GUIDELINE';

export type VerificationStatus = 'Verified' | '[UNVERIFIED]';

export type SentimentLabel = 'positive' | 'neutral' | 'negative';

export interface SocialAccount {
  id: string;
  workspace_id: string;
  platform: PlatformType;
  account_handle: string;
  external_account_id?: string;
  token_expires_at?: string;
  daily_upload_limit: number;
  is_active: boolean;
}

export interface ContentSeries {
  id: string;
  workspace_id: string;
  name: string;
  description?: string;
  drive_folder_id?: string;
  created_at: string;
}

export interface MasterContent {
  id: string;
  workspace_id: string;
  series_id: string | null;
  series_name?: string | null;
  parent_content_id: string | null;
  title: string;
  content_type: 'education' | 'general' | 'viral';
  hook_type: string | null;
  script_dsl: string;
  status: ContentStatus;
  version: number;
  drive_folder_id: string | null;
  latest_validation_score?: number | null;
  latest_validation_passed?: boolean | null;
  created_at?: string;
  updated_at: string;
}

export type DriveAssetRole = 'script_md' | 'raw_video' | 'final_vertical' | 'thumbnail';

export interface DriveFileMetadata {
  id: string;
  name: string;
  size_bytes: number | null;
  mime_type: string;
  modified_time: string;
}

export interface LinkDriveAssetRequest {
  drive_file_id: string;
  version: number;
  asset_role?: DriveAssetRole;
}

export interface DriveAsset {
  id: string;
  master_content_id: string;
  drive_file_id: string;
  file_name: string;
  asset_role: DriveAssetRole;
  mime_type: string;
  file_size_bytes?: number | null;
  thumbnail_url: string | null;
  last_synced_at: string;
}

export interface LinkedDriveAssetResponse extends DriveAsset {
  content_version: number;
}

export type PublicationPlatform = 'instagram';

export type SocialAccountStatus = 'active' | 'disabled';

export interface ManagedSocialAccount {
  id: string;
  platform: PublicationPlatform;
  external_account_id: string;
  display_name: string;
  status: SocialAccountStatus;
  warning?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CreateSocialAccountRequest {
  platform: PublicationPlatform;
  external_account_id: string;
  access_token: string;
  label?: string;
}

export type PublicationStatus = 'queued' | 'processing' | 'published' | 'failed';

export interface CreatePublicationRequest {
  platform: PublicationPlatform;
  asset_id: string;
  account_id: string;
  caption?: string;
}

export interface PublicationRecord {
  id: string;
  master_content_id: string;
  drive_asset_id: string;
  social_account_id: string | null;
  platform: PublicationPlatform;
  status: PublicationStatus;
  container_id: string | null;
  media_id: string | null;
  error_code: string | null;
  error_message: string | null;
  created_at: string;
  updated_at: string;
}

export type DerivedContentStatus = 'draft' | 'perlu_perbaikan' | 'tervalidasi' | 'siap_unggah';

export interface DashboardStatusCounts {
  draft: number;
  perlu_perbaikan: number;
  tervalidasi: number;
  siap_unggah: number;
}

export interface DashboardSeriesSummary {
  series_id: string | null;
  series_name: string;
  total_contents: number;
  status_counts: DashboardStatusCounts;
}

export interface DashboardRecentContent {
  id: string;
  title: string;
  series_id: string | null;
  series_name: string | null;
  content_type: 'education' | 'general' | 'viral';
  derived_status: DerivedContentStatus;
  latest_validation_score: number | null;
  video_asset_count: number;
  updated_at: string;
}

export interface DashboardSummaryResponse {
  workspace_id: string;
  total_contents: number;
  status_counts: DashboardStatusCounts;
  active_validated_count: number;
  average_validation_score: number | null;
  by_series: DashboardSeriesSummary[];
  recent_contents: DashboardRecentContent[];
}

export interface ParseDiagnostic {
  code: string;
  line_number: number;
  message: string;
}

export interface ValidationIssue {
  rule_id: string;
  rule_name?: string;
  severity: ValidationSeverity;
  verification_status: VerificationStatus;
  line_start: number | null;
  line_end: number | null;
  message: string;
  measured_detail?: string | null;
  citation: string;
  reference_path: string;
}

export interface ValidationRunResult {
  id: string;
  master_content_id: string;
  validator_type: 'dsl' | 'ui_safe_zone';
  ruleset_version: string;
  score: number;
  passed: boolean;
  hard_failure_count?: number;
  guideline_count?: number;
  evaluated_rule_count?: number;
  parse_diagnostics?: ParseDiagnostic[];
  issues: ValidationIssue[];
  created_at?: string;
}

export interface BatchScheduleRequest {
  base_start_time: string;
  stagger_min_minutes: number;
  stagger_max_minutes: number;
  variant_ids: string[];
}

export interface ScheduledSlot {
  variant_id: string;
  account_handle?: string;
  platform?: PlatformType;
  scheduled_at: string;
  applied_delay_minutes: number;
}

export interface BatchScheduleResponse {
  job_id: string;
  scheduled_slots: ScheduledSlot[];
}

export interface HookMatrixRow {
  hook_type: string;
  sample_size: number;
  avg_retention_3s: number;
  avg_completion_rate: number;
}

export interface SeriesBenchmarkRow {
  series_id: string;
  series_name: string;
  published_count: number;
  avg_views: number;
  avg_completion_rate: number;
  recommendation: 'continue' | 'pivot' | 'pause';
}

export interface SentimentGapRow {
  master_content_id: string;
  title: string;
  views: number;
  negative_sentiment_ratio: number;
  diagnostic_flag: string;
}
