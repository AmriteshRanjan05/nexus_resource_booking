# Database Schema Design — Nexus (MySQL 8 / InnoDB)

All tables use `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci` and UTC `DATETIME(3)` timestamps.

## Core Tables

1. **`users`**
   - `id` (CHAR(36) PK), `email` (VARCHAR(255) UNIQUE NOT NULL), `name` (VARCHAR(120) NOT NULL), `password_hash` (VARCHAR(255) NOT NULL), `role` (ENUM('admin', 'member') NOT NULL DEFAULT 'member'), `created_at`, `updated_at`
2. **`sessions`**
   - `id` (CHAR(36) PK), `user_id` (CHAR(36) FK -> `users.id` ON DELETE CASCADE), `token_hash` (CHAR(64) UNIQUE NOT NULL), `expires_at` (DATETIME(3)), `created_at`
   - Index: `(user_id)`, `(expires_at)`
3. **`resources`**
   - `id` (CHAR(36) PK), `name` (VARCHAR(160) NOT NULL), `category` (VARCHAR(80) NOT NULL), `description` (TEXT), `location` (VARCHAR(160)), `capacity` (INT NOT NULL DEFAULT 1), `timezone` (VARCHAR(64) NOT NULL DEFAULT 'UTC'), `is_active` (BOOLEAN NOT NULL DEFAULT TRUE), `created_by` (CHAR(36) FK -> `users.id`), `created_at`, `updated_at`
   - Index: `(category, is_active)`, `(is_active, name)`
   - **Locking role:** `SELECT ... FROM resources WHERE id = ? FOR UPDATE` acquires row-level `X` lock during booking writes.
4. **`resource_availability_windows`**
   - `id` (CHAR(36) PK), `resource_id` (CHAR(36) FK -> `resources.id` ON DELETE CASCADE), `day_of_week` (TINYINT NOT NULL, 0=Sunday..6=Saturday), `start_minute` (SMALLINT NOT NULL, 0..1439), `end_minute` (SMALLINT NOT NULL, 1..1440)
   - Check constraint: `start_minute < end_minute`, `day_of_week BETWEEN 0 AND 6`
   - Index: `(resource_id, day_of_week)`
5. **`bookings`**
   - `id` (CHAR(36) PK), `resource_id` (CHAR(36) FK -> `resources.id`), `user_id` (CHAR(36) FK -> `users.id`), `title` (VARCHAR(200) NOT NULL), `notes` (TEXT), `start_at` (DATETIME(3) NOT NULL), `end_at` (DATETIME(3) NOT NULL), `status` (ENUM('pending', 'confirmed', 'cancelled') NOT NULL DEFAULT 'confirmed'), `idempotency_key` (VARCHAR(128) NULL), `request_hash` (CHAR(64) NULL), `cancelled_at` (DATETIME(3) NULL), `cancelled_by` (CHAR(36) NULL FK -> `users.id`), `created_at`, `updated_at`
   - Check constraint: `start_at < end_at`
   - Composite index for fast overlap scans: `(resource_id, status, start_at, end_at)`
   - Index for user reservations: `(user_id, start_at)`
   - Unique index for idempotent creation: `UNIQUE (user_id, idempotency_key)`
6. **`booking_audit_logs`**
   - `id` (CHAR(36) PK), `booking_id` (CHAR(36) FK -> `bookings.id` ON DELETE CASCADE), `actor_id` (CHAR(36) FK -> `users.id`), `action` (ENUM('CREATED', 'CONFIRMED', 'CANCELLED')), `details` (JSON), `created_at`
   - Index: `(booking_id, created_at)`
