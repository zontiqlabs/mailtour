// Package db holds the PostgreSQL schema (migrations/), the queries (queries/), and the Go code that
// sqlc generates from them.
package db

//go:generate go tool sqlc generate
