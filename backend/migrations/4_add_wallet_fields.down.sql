ALTER TABLE wallets
    DROP COLUMN IF EXISTS is_frozen,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS icon;
