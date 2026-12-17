package migrations

import _ "embed"

// InitSQL contains the embedded initial TimescaleDB schema DDL.
//
//go:embed 001_init.sql
var InitSQL string
