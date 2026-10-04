package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"kea-api/internal/models"
)

type DBExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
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

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS companies (
            id VARCHAR(36) PRIMARY KEY,
            org_id VARCHAR(64) NOT NULL,
            company_number VARCHAR(8) NOT NULL,
            company_name TEXT NOT NULL,
            utr VARCHAR(10) NOT NULL DEFAULT '',
            address JSONB,
            principal_activities TEXT NOT NULL DEFAULT '',
            created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
            UNIQUE (org_id, company_number)
        )`,
	`CREATE TABLE IF NOT EXISTS filings (
            filing_id VARCHAR(50) PRIMARY KEY,
            type VARCHAR(20) NOT NULL,
            company_number VARCHAR(8) NOT NULL,
            utr VARCHAR(10),
            period_end DATE,
            status VARCHAR(50) NOT NULL,
            hmrc_status VARCHAR(50),
            hmrc_correlation_id VARCHAR(255),
            created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
            updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
        )`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS org_id VARCHAR(64) NOT NULL DEFAULT ''`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS company_id VARCHAR(36) NOT NULL DEFAULT ''`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS company_name TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS environment VARCHAR(10) NOT NULL DEFAULT 'live'`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS payload JSONB`,
	// Store the final HMRC response (success or error) for UI display.
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS hmrc_response JSONB`,
	// Companies House submission state. The submission number is allocated
	// before the request is sent, so it is recorded even when the outcome
	// is unknown — which is exactly when it is needed to resolve the
	// submission later.
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS ch_submission_id VARCHAR(32)`,
	`ALTER TABLE filings ADD COLUMN IF NOT EXISTS ch_status VARCHAR(50)`,
	// Software Filing counters, scoped to the presenter rather than the
	// organization: Companies House requires transaction IDs and
	// submission numbers to be unique across the presenter, so every
	// organization's filings draw from one shared sequence. A per-org
	// counter would collide as soon as two organizations filed.
	`CREATE TABLE IF NOT EXISTS ch_filing_counters (
            presenter_id VARCHAR(64) PRIMARY KEY,
            transaction_id BIGINT NOT NULL DEFAULT 0,
            submission_id BIGINT NOT NULL DEFAULT 0
        )`,
	`CREATE INDEX IF NOT EXISTS idx_filings_org_id ON filings (org_id, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_companies_org_id ON companies (org_id)`,
}

// EnsureSchema creates the necessary tables if they don't exist.
func EnsureSchema(ctx context.Context) error {
	for _, stmt := range schemaStatements {
		if _, err := Pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// CompanyRecord is the persisted form of a saved company profile.
type CompanyRecord struct {
	ID                  string
	OrgID               string
	CompanyNumber       string
	CompanyName         string
	UTR                 string
	Address             *models.Address
	PrincipalActivities string
	CreatedAt           time.Time
}

// FilingRecord is the persisted form of a filing.
type FilingRecord struct {
	FilingID          string
	FilingType        string
	OrgID             string
	CompanyID         string
	CompanyNumber     string
	CompanyName       string
	UTR               string
	PeriodEnd         string
	Environment       string
	Status            string
	HMRCStatus        string
	HMRCCorrelationID string
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// Payload is the raw request snapshot kept for DRAFT filings so progress
	// can be resumed or audited; nil for submitted filings.
	Payload []byte
	// HMRCResponse stores the final GovTalk response (success or error) as JSON.
	HMRCResponse json.RawMessage `json:"hmrc_response,omitempty"`

	// CHSubmissionID is the Companies House submission number in S00001 form.
	// CHStatus is the status Companies House last reported for it. Both are
	// set only on ch_accounts filings.
	CHSubmissionID string
	CHStatus       string
}

const filingColumns = `filing_id, type, org_id, company_id, company_number, company_name,
	utr, period_end, environment, status, hmrc_status, hmrc_correlation_id,
	payload, hmrc_response, ch_submission_id, ch_status, created_at, updated_at`

func scanFiling(row interface{ Scan(dest ...any) error }) (*FilingRecord, error) {
	var f FilingRecord
	var hmrcStatus, corrID, chSub, chStatus *string
	var periodEnd *time.Time
	var payload []byte
	var hmrcResponse []byte
	err := row.Scan(&f.FilingID, &f.FilingType, &f.OrgID, &f.CompanyID, &f.CompanyNumber, &f.CompanyName,
		&f.UTR, &periodEnd, &f.Environment, &f.Status, &hmrcStatus, &corrID,
		&payload, &hmrcResponse, &chSub, &chStatus, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if periodEnd != nil {
		f.PeriodEnd = periodEnd.Format("2006-01-02")
	}
	if hmrcStatus != nil {
		f.HMRCStatus = *hmrcStatus
	}
	if corrID != nil {
		f.HMRCCorrelationID = *corrID
	}
	if chSub != nil {
		f.CHSubmissionID = *chSub
	}
	if chStatus != nil {
		f.CHStatus = *chStatus
	}
	f.Payload = payload
	f.HMRCResponse = hmrcResponse
	return &f, nil
}

// FilingRepository is the persistence seam for filings: Postgres in
// production, a seeded in-memory store under MOCK_MODE.
type FilingRepository interface {
	// Ready reports whether the store can serve requests.
	Ready() bool
	CreateFiling(ctx context.Context, filingID, filingType, orgID, companyID, companyNumber, companyName, utr, periodEnd, environment, status string, payload []byte) error
	UpdateState(ctx context.Context, filingId string, status string, hmrcStatus string, hmrcCorrelationId string) error
	GetState(ctx context.Context, filingId string) (string, string, error)
	GetFiling(ctx context.Context, filingID string) (*FilingRecord, error)
	ListFilings(ctx context.Context, orgID string) ([]FilingRecord, error)
	UpsertDraft(ctx context.Context, rec *FilingRecord, payload []byte) error
	DeleteDraft(ctx context.Context, orgID, filingID string) (bool, error)
	SaveResponse(ctx context.Context, filingId string, response json.RawMessage) error
	// UpdateCHState records the outcome of a Companies House submission
	// without disturbing the HMRC columns, which a Companies House filing
	// never populates.
	UpdateCHState(ctx context.Context, filingId string, status string, chStatus string, chSubmissionId string) error
}

// CHCounterRepository hands out the Companies House Software Filing counters:
// the transaction ID and the submission number.
//
// Both sequences are scoped to the presenter, not to an organization, because
// Companies House requires them to be unique across the presenter. A
// per-organization counter would collide the moment two organizations filed
// through the same presenter account.
type CHCounterRepository interface {
	// Ready reports whether the counters can serve requests.
	Ready() bool
	NextCHTransactionID(ctx context.Context, presenterID string) (int64, error)
	NextCHSubmissionID(ctx context.Context, presenterID string) (int64, error)
}

// CompanyRepository is the persistence seam for saved companies.
type CompanyRepository interface {
	// Ready reports whether the store can serve requests.
	Ready() bool
	CreateCompany(ctx context.Context, c *CompanyRecord) error
	GetCompany(ctx context.Context, orgID, id string) (*CompanyRecord, error)
	GetCompanyByNumber(ctx context.Context, orgID, companyNumber string) (*CompanyRecord, error)
	ListCompanies(ctx context.Context, orgID string) ([]CompanyRecord, error)
	DeleteCompany(ctx context.Context, orgID, id string) error
}

// FilingStore represents the Postgres repository for filings.
type FilingStore struct{}

// Ready reports whether the Postgres pool is configured.
func (s *FilingStore) Ready() bool { return Pool != nil }

func NewFilingStore() *FilingStore {
	return &FilingStore{}
}

// CreateFiling persists a new filing with ownership and routing metadata.
// payload is an optional snapshot (credentials stripped) of the request that
// produced this filing, kept so the submission can be reconstructed later
// for viewing or printing; pass nil when there is nothing to store.
func (s *FilingStore) CreateFiling(ctx context.Context, filingID, filingType, orgID, companyID, companyNumber, companyName, utr, periodEnd, environment, status string, payload []byte) error {
	query := `INSERT INTO filings (filing_id, type, org_id, company_id, company_number, company_name, utr, period_end, environment, status, payload)
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	_, err := Pool.Exec(ctx, query, filingID, filingType, orgID, companyID, companyNumber, companyName, utr, periodEnd, environment, status, payload)
	return err
}

// UpdateState transitions a filing's state machine status.
func (s *FilingStore) SaveResponse(ctx context.Context, filingId string, response json.RawMessage) error {
	query := `UPDATE filings SET hmrc_response = $1, updated_at = CURRENT_TIMESTAMP WHERE filing_id = $2`
	_, err := Pool.Exec(ctx, query, response, filingId)
	return err
}

func (s *FilingStore) UpdateState(ctx context.Context, filingId string, status string, hmrcStatus string, hmrcCorrelationId string) error {
	query := `UPDATE filings SET status = $1, hmrc_status = $2, hmrc_correlation_id = $3, updated_at = CURRENT_TIMESTAMP WHERE filing_id = $4`
	_, err := Pool.Exec(ctx, query, status, hmrcStatus, hmrcCorrelationId, filingId)
	return err
}

// UpdateCHState records a Companies House submission's status and submission
// number. The HMRC columns are left alone: a Companies House filing never
// populates them, and blanking them would erase a prior CT600 filing's state
// if a record were ever reused.
func (s *FilingStore) UpdateCHState(ctx context.Context, filingId string, status string, chStatus string, chSubmissionId string) error {
	query := `UPDATE filings SET status = $1, ch_status = $2, ch_submission_id = $3, updated_at = CURRENT_TIMESTAMP WHERE filing_id = $4`
	_, err := Pool.Exec(ctx, query, status, chStatus, chSubmissionId, filingId)
	return err
}

// nextCHCounter atomically increments one counter column for a presenter and
// returns the new value. The INSERT ... ON CONFLICT form means the row is
// created on first use and never needs a separate bootstrap step, and the
// increment is serialised by the row lock, so two concurrent filings cannot be
// handed the same identifier.
func (s *FilingStore) nextCHCounter(ctx context.Context, presenterID, column string) (int64, error) {
	// column is not user input; it is one of two compile-time constants.
	query := `INSERT INTO ch_filing_counters (presenter_id, ` + column + `)
	          VALUES ($1, 1)
	          ON CONFLICT (presenter_id) DO UPDATE SET ` + column + ` = ch_filing_counters.` + column + ` + 1
	          RETURNING ` + column
	var n int64
	if err := Pool.QueryRow(ctx, query, presenterID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// NextCHTransactionID implements CHCounterRepository.
func (s *FilingStore) NextCHTransactionID(ctx context.Context, presenterID string) (int64, error) {
	return s.nextCHCounter(ctx, presenterID, "transaction_id")
}

// NextCHSubmissionID implements CHCounterRepository.
func (s *FilingStore) NextCHSubmissionID(ctx context.Context, presenterID string) (int64, error) {
	return s.nextCHCounter(ctx, presenterID, "submission_id")
}
func (s *FilingStore) GetState(ctx context.Context, filingId string) (string, string, error) {
	var status, corrID string
	var maybeCorrID *string // to handle null correlation_id

	query := `SELECT status, hmrc_correlation_id FROM filings WHERE filing_id = $1`
	err := Pool.QueryRow(ctx, query, filingId).Scan(&status, &maybeCorrID)
	if maybeCorrID != nil {
		corrID = *maybeCorrID
	}
	return status, corrID, err
}

// GetFiling fetches the full filing record by ID.
func (s *FilingStore) GetFiling(ctx context.Context, filingID string) (*FilingRecord, error) {
	row := Pool.QueryRow(ctx, `SELECT `+filingColumns+` FROM filings WHERE filing_id = $1`, filingID)
	return scanFiling(row)
}

// ListFilings returns an org's filings, newest first.
func (s *FilingStore) ListFilings(ctx context.Context, orgID string) ([]FilingRecord, error) {
	rows, err := Pool.Query(ctx, `SELECT `+filingColumns+` FROM filings WHERE org_id = $1 ORDER BY created_at DESC LIMIT 100`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var filings []FilingRecord
	for rows.Next() {
		f, err := scanFiling(rows)
		if err != nil {
			return nil, err
		}
		filings = append(filings, *f)
	}
	return filings, rows.Err()
}

// UpsertDraft inserts a draft filing, or refreshes the snapshot of an
// existing draft. The conflict guard refuses to overwrite a row that has
// left DRAFT (e.g. a filing submitted after the save was queued).
func (s *FilingStore) UpsertDraft(ctx context.Context, rec *FilingRecord, payload []byte) error {
	query := `INSERT INTO filings (filing_id, type, org_id, company_id, company_number, company_name, utr, period_end, environment, status, payload)
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	          ON CONFLICT (filing_id) DO UPDATE SET
	            company_id = EXCLUDED.company_id,
	            company_number = EXCLUDED.company_number,
	            company_name = EXCLUDED.company_name,
	            utr = EXCLUDED.utr,
	            period_end = EXCLUDED.period_end,
	            environment = EXCLUDED.environment,
	            payload = EXCLUDED.payload,
	            updated_at = CURRENT_TIMESTAMP
	          WHERE filings.status = 'DRAFT'`
	_, err := Pool.Exec(ctx, query, rec.FilingID, rec.FilingType, rec.OrgID, rec.CompanyID,
		rec.CompanyNumber, rec.CompanyName, rec.UTR, rec.PeriodEnd, rec.Environment, rec.Status, payload)
	return err
}

// DeleteDraft removes an org's draft filing and reports whether a row went.
func (s *FilingStore) DeleteDraft(ctx context.Context, orgID, filingID string) (bool, error) {
	tag, err := Pool.Exec(ctx, `DELETE FROM filings WHERE filing_id = $1 AND org_id = $2 AND status = 'DRAFT'`, filingID, orgID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// CompanyStore represents the Postgres repository for saved companies.
type CompanyStore struct{}

// Ready reports whether the Postgres pool is configured.
func (s *CompanyStore) Ready() bool { return Pool != nil }

func NewCompanyStore() *CompanyStore {
	return &CompanyStore{}
}

// CreateCompany persists a new company profile.
func (s *CompanyStore) CreateCompany(ctx context.Context, c *CompanyRecord) error {
	var addressJSON []byte
	if c.Address != nil {
		var err error
		addressJSON, err = json.Marshal(c.Address)
		if err != nil {
			return err
		}
	}
	query := `INSERT INTO companies (id, org_id, company_number, company_name, utr, address, principal_activities)
	          VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := Pool.Exec(ctx, query, c.ID, c.OrgID, c.CompanyNumber, c.CompanyName, c.UTR, addressJSON, c.PrincipalActivities)
	return err
}

func scanCompany(row interface{ Scan(dest ...any) error }) (*CompanyRecord, error) {
	var c CompanyRecord
	var addressJSON []byte
	err := row.Scan(&c.ID, &c.OrgID, &c.CompanyNumber, &c.CompanyName, &c.UTR, &addressJSON, &c.PrincipalActivities, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	if len(addressJSON) > 0 {
		var addr models.Address
		if err := json.Unmarshal(addressJSON, &addr); err == nil {
			c.Address = &addr
		}
	}
	return &c, nil
}

// GetCompany fetches a company by ID, scoped to its owning org.
func (s *CompanyStore) GetCompany(ctx context.Context, orgID, id string) (*CompanyRecord, error) {
	row := Pool.QueryRow(ctx,
		`SELECT id, org_id, company_number, company_name, utr, address, principal_activities, created_at
		 FROM companies WHERE id = $1 AND org_id = $2`, id, orgID)
	return scanCompany(row)
}

// GetCompanyByNumber fetches a company by registration number within an org.
func (s *CompanyStore) GetCompanyByNumber(ctx context.Context, orgID, companyNumber string) (*CompanyRecord, error) {
	row := Pool.QueryRow(ctx,
		`SELECT id, org_id, company_number, company_name, utr, address, principal_activities, created_at
		 FROM companies WHERE org_id = $1 AND company_number = $2`, orgID, companyNumber)
	return scanCompany(row)
}

// ListCompanies returns an org's companies, newest first.
func (s *CompanyStore) ListCompanies(ctx context.Context, orgID string) ([]CompanyRecord, error) {
	rows, err := Pool.Query(ctx,
		`SELECT id, org_id, company_number, company_name, utr, address, principal_activities, created_at
		 FROM companies WHERE org_id = $1 ORDER BY created_at DESC LIMIT 100`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var companies []CompanyRecord
	for rows.Next() {
		c, err := scanCompany(rows)
		if err != nil {
			return nil, err
		}
		companies = append(companies, *c)
	}
	return companies, rows.Err()
}

// DeleteCompany removes a company profile from an org.
func (s *CompanyStore) DeleteCompany(ctx context.Context, orgID, id string) error {
	tag, err := Pool.Exec(ctx, `DELETE FROM companies WHERE id = $1 AND org_id = $2`, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
