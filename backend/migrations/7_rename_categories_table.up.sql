-- Rename categories to transaction_categories so the concept is
-- unambiguous next to wallets and transactions.
ALTER TABLE IF EXISTS categories RENAME TO transaction_categories;
ALTER INDEX IF EXISTS idx_categories_user_id RENAME TO idx_transaction_categories_user_id;
ALTER INDEX IF EXISTS idx_categories_parent_id RENAME TO idx_transaction_categories_parent_id;
ALTER INDEX IF EXISTS idx_categories_deleted_at RENAME TO idx_transaction_categories_deleted_at;
ALTER INDEX IF EXISTS idx_categories_user_parent_name_active RENAME TO idx_transaction_categories_user_parent_name_active;
ALTER TABLE IF EXISTS transaction_categories RENAME CONSTRAINT categories_pkey TO transaction_categories_pkey;
