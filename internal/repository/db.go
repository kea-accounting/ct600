package repository

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DBExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Close()
	Ping(ctx context.Context) error
}

var Pool DBExecutor

func InitDB(connStr string) error {
	config, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return fmt.Errorf("failed to parse db config: %w", err)
	}

	p, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return fmt.Errorf("failed to create pool: %w", err)
	}

	// Ping to verify connection
	if err := p.Ping(context.Background()); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	Pool = p
	log.Println("Database connection pool established")
	return nil
}

func CloseDB() {
	if Pool != nil {
		Pool.Close()
	}
}

// EnsureSchema creates the necessary tables if they don't exist
func EnsureSchema(ctx context.Context) error {
	query := `
	CREATE TABLE IF NOT EXISTS filings (
		filing_id VARCHAR(50) PRIMARY KEY,
		type VARCHAR(20) NOT NULL,
		company_number VARCHAR(8) NOT NULL,
		utr VARCHAR(10),
		period_end DATE,
		status VARCHAR(50) NOT NULL,
		hmrc_status VARCHAR(50),
		ch_status VARCHAR(50),
		hmrc_correlation_id VARCHAR(255),
		ch_submission_number VARCHAR(255),
		created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);
	`
	_, err := Pool.Exec(ctx, query)
	return err
}

// FilingStore represents the Postgres repository for filings
type FilingStore struct{}

func NewFilingStore() *FilingStore {
	return &FilingStore{}
}

func (s *FilingStore) CreateFiling(ctx context.Context, filingId, filingType, companyNumber, utr, periodEnd, status string) error {
	query := `INSERT INTO filings (filing_id, type, company_number, utr, period_end, status) 
	          VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := Pool.Exec(ctx, query, filingId, filingType, companyNumber, utr, periodEnd, status)
	return err
}

func (s *FilingStore) UpdateState(ctx context.Context, filingId string, status string, hmrcStatus string, hmrcCorrelationId string) error {
	query := `UPDATE filings SET status = $1, hmrc_status = $2, hmrc_correlation_id = $3, updated_at = CURRENT_TIMESTAMP WHERE filing_id = $4`
	_, err := Pool.Exec(ctx, query, status, hmrcStatus, hmrcCorrelationId, filingId)
	return err
}

func (s *FilingStore) GetState(ctx context.Context, filingId string) (string, string, error) {
	var status, hmrcStatus string
	var maybeCorrID *string // to handle null correlation_id

	query := `SELECT status, hmrc_correlation_id FROM filings WHERE filing_id = $1`
	err := Pool.QueryRow(ctx, query, filingId).Scan(&status, &maybeCorrID)
	if maybeCorrID != nil {
		hmrcStatus = *maybeCorrID
	}
	return status, hmrcStatus, err
}
