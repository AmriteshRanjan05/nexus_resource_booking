CREATE TABLE IF NOT EXISTS service_metadata (
  meta_key VARCHAR(100) PRIMARY KEY,
  meta_value VARCHAR(255) NOT NULL,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO service_metadata (meta_key, meta_value)
VALUES ('schema_initialized', 'true')
ON DUPLICATE KEY UPDATE meta_value = VALUES(meta_value);
