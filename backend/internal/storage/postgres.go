package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"iot-backend/internal/model"
	"iot-backend/migrations"
)

// ErrDeviceNotFound is returned when querying history for an unknown device ID.
var ErrDeviceNotFound = errors.New("device not found")

// Repository defines persistence operations needed by ingestion and API layers.
type Repository interface {
	Ping(ctx context.Context) error
	SaveTelemetry(ctx context.Context, t model.ValidatedTelemetry) error
	ListDevices(ctx context.Context) ([]model.DeviceSummary, error)
	GetDeviceHistory(ctx context.Context, deviceID string, window time.Duration) ([]model.TelemetryPoint, error)
	PruneOldTelemetry(ctx context.Context, retention time.Duration) (int64, error)
}

// PostgresStore implements Repository backed by TimescaleDB / PostgreSQL.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore creates a connection pool and retries transiently during startup.
func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 16
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute

	var pool *pgxpool.Pool
	for attempt := 1; attempt <= 15; attempt++ {
		pool, err = pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			err = pool.Ping(pingCtx)
			cancel()
			if err == nil {
				return &PostgresStore{pool: pool}, nil
			}
			pool.Close()
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	return nil, fmt.Errorf("connect database after retries: %w", err)
}

// Close releases all pooled database connections.
func (s *PostgresStore) Close() {
	s.pool.Close()
}

// Ping verifies database connectivity.
func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// RunMigrations applies the idempotent embedded SQL schema.
func (s *PostgresStore) RunMigrations(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, migrations.InitSQL)
	if err != nil {
		return fmt.Errorf("apply embedded migrations: %w", err)
	}
	return nil
}

// SaveTelemetry upserts the device snapshot and inserts the time-series point.
// Running the upsert and insert as separate committed statements avoids holding a
// RowExclusiveLock on devices while TimescaleDB initializes a new chunk with an FK.
func (s *PostgresStore) SaveTelemetry(ctx context.Context, t model.ValidatedTelemetry) error {
	const upsertDeviceSQL = `
		INSERT INTO devices (
			device_id, latitude, longitude, last_temperature_c, last_humidity_pct, last_seen_at
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (device_id) DO UPDATE SET
			latitude = CASE
				WHEN EXCLUDED.last_seen_at >= devices.last_seen_at THEN EXCLUDED.latitude
				ELSE devices.latitude
			END,
			longitude = CASE
				WHEN EXCLUDED.last_seen_at >= devices.last_seen_at THEN EXCLUDED.longitude
				ELSE devices.longitude
			END,
			last_temperature_c = CASE
				WHEN EXCLUDED.last_seen_at >= devices.last_seen_at THEN EXCLUDED.last_temperature_c
				ELSE devices.last_temperature_c
			END,
			last_humidity_pct = CASE
				WHEN EXCLUDED.last_seen_at >= devices.last_seen_at THEN EXCLUDED.last_humidity_pct
				ELSE devices.last_humidity_pct
			END,
			last_seen_at = GREATEST(devices.last_seen_at, EXCLUDED.last_seen_at),
			updated_at = NOW();
	`

	const insertTelemetrySQL = `
		INSERT INTO telemetry (
			recorded_at, device_id, temperature_c, humidity_pct, latitude, longitude
		) VALUES ($1, $2, $3, $4, $5, $6);
	`

	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := s.pool.Exec(ctx, upsertDeviceSQL,
			t.DeviceID,
			t.Location.Latitude,
			t.Location.Longitude,
			t.TemperatureC,
			t.HumidityPct,
			t.RecordedAt,
		); err != nil {
			if isDeadlockErr(err) && attempt < 3 {
				time.Sleep(time.Duration(attempt*25) * time.Millisecond)
				continue
			}
			return fmt.Errorf("upsert device %s: %w", t.DeviceID, err)
		}

		if _, err := s.pool.Exec(ctx, insertTelemetrySQL,
			t.RecordedAt,
			t.DeviceID,
			t.TemperatureC,
			t.HumidityPct,
			t.Location.Latitude,
			t.Location.Longitude,
		); err != nil {
			if isDeadlockErr(err) && attempt < 3 {
				time.Sleep(time.Duration(attempt*25) * time.Millisecond)
				continue
			}
			return fmt.Errorf("insert telemetry %s: %w", t.DeviceID, err)
		}
		return nil
	}
	return nil
}

func isDeadlockErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}

// ListDevices returns all registered devices sorted by device_id.
func (s *PostgresStore) ListDevices(ctx context.Context) ([]model.DeviceSummary, error) {
	const query = `
		SELECT device_id, latitude, longitude, last_temperature_c, last_humidity_pct, last_seen_at
		FROM devices
		ORDER BY device_id ASC;
	`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	devices := make([]model.DeviceSummary, 0)
	for rows.Next() {
		var d model.DeviceSummary
		if err := rows.Scan(
			&d.DeviceID,
			&d.Location.Latitude,
			&d.Location.Longitude,
			&d.TemperatureC,
			&d.HumidityPct,
			&d.LastSeenAt,
		); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		d.LastSeenAt = d.LastSeenAt.UTC()
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

// GetDeviceHistory returns ascending time-series readings for deviceID over the trailing window.
func (s *PostgresStore) GetDeviceHistory(ctx context.Context, deviceID string, window time.Duration) ([]model.TelemetryPoint, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM devices WHERE device_id = $1)`, deviceID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check device existence: %w", err)
	}
	if !exists {
		return nil, ErrDeviceNotFound
	}

	const query = `
		SELECT recorded_at, temperature_c, humidity_pct
		FROM telemetry
		WHERE device_id = $1
		  AND recorded_at >= NOW() - $2::interval
		ORDER BY recorded_at ASC;
	`

	intervalArg := fmt.Sprintf("%d seconds", int(window.Seconds()))
	rows, err := s.pool.Query(ctx, query, deviceID, intervalArg)
	if err != nil {
		return nil, fmt.Errorf("query telemetry history: %w", err)
	}
	defer rows.Close()

	points := make([]model.TelemetryPoint, 0)
	for rows.Next() {
		var pt model.TelemetryPoint
		if err := rows.Scan(&pt.Timestamp, &pt.TemperatureC, &pt.HumidityPct); err != nil {
			return nil, fmt.Errorf("scan telemetry point: %w", err)
		}
		pt.Timestamp = pt.Timestamp.UTC()
		points = append(points, pt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry points: %w", err)
	}
	return points, nil
}

// PruneOldTelemetry deletes telemetry rows older than the configured retention period.
func (s *PostgresStore) PruneOldTelemetry(ctx context.Context, retention time.Duration) (int64, error) {
	intervalArg := fmt.Sprintf("%d seconds", int(retention.Seconds()))
	tag, err := s.pool.Exec(ctx, `DELETE FROM telemetry WHERE recorded_at < NOW() - $1::interval`, intervalArg)
	if err != nil {
		return 0, fmt.Errorf("prune telemetry: %w", err)
	}
	return tag.RowsAffected(), nil
}
