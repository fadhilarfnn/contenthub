-- ============================================================
-- File      : 000006_social_accounts_and_publications.sql
-- Proyek    : ContentHub (apps/api-go/internal/db/migrations)
-- Deskripsi : Adaptasi idempoten tabel social_accounts untuk multi-akun Instagram
--             terenkripsi AES-256-GCM (token_ciphertext/token_nonce BYTEA) serta
--             tautan social_account_id pada tabel publications.
-- ============================================================

-- Pastikan kolom-kolom multi-akun tersedia pada tabel social_accounts eksisting (000001_init.sql).
ALTER TABLE social_accounts
    ADD COLUMN IF NOT EXISTS display_name TEXT NOT NULL DEFAULT '';

ALTER TABLE social_accounts
    ADD COLUMN IF NOT EXISTS token_ciphertext BYTEA;

ALTER TABLE social_accounts
    ADD COLUMN IF NOT EXISTS token_nonce BYTEA;

ALTER TABLE social_accounts
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';

-- Longgarkan NOT NULL pada kolom legacy yang tidak dipakai oleh alur baru.
ALTER TABLE social_accounts
    ALTER COLUMN account_handle DROP NOT NULL;

ALTER TABLE social_accounts
    ALTER COLUMN encrypted_access_token DROP NOT NULL;

ALTER TABLE social_accounts
    ALTER COLUMN workspace_id SET DEFAULT '00000000-0000-0000-0000-000000000001'::uuid;

-- Sinkronisasi display_name / status dari kolom legacy bila ada baris lama.
UPDATE social_accounts
SET display_name = COALESCE(NULLIF(display_name, ''), account_handle, external_account_id)
WHERE display_name = '';

UPDATE social_accounts
SET status = CASE WHEN is_active THEN 'active' ELSE 'disabled' END
WHERE status NOT IN ('active', 'disabled');

-- Constraint platform ('instagram') dan status ('active' | 'disabled') secara idempoten.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'social_accounts_platform_instagram_check'
          AND conrelid = 'social_accounts'::regclass
    ) THEN
        ALTER TABLE social_accounts
            ADD CONSTRAINT social_accounts_platform_instagram_check
            CHECK (platform = 'instagram'::platform_type);
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'social_accounts_status_check'
          AND conrelid = 'social_accounts'::regclass
    ) THEN
        ALTER TABLE social_accounts
            ADD CONSTRAINT social_accounts_status_check
            CHECK (status IN ('active', 'disabled'));
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_social_accounts_platform_external_id
    ON social_accounts(platform, external_account_id);

-- Tambahkan FK social_account_id pada publications (nullable untuk baris lama).
ALTER TABLE publications
    ADD COLUMN IF NOT EXISTS social_account_id UUID REFERENCES social_accounts(id) ON DELETE SET NULL;

-- Perbarui indeks unik aktif agar satu video boleh diunggah ke beberapa akun berbeda.
DROP INDEX IF EXISTS idx_publications_active_asset_platform;

CREATE UNIQUE INDEX IF NOT EXISTS idx_publications_active_asset_platform_account
    ON publications(drive_asset_id, platform, social_account_id)
    WHERE status IN ('queued', 'processing');
