package ch

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
)

// PackageMetadata describes the filing carried in an accounts package.
type PackageMetadata struct {
	CompanyNumber string `json:"company_number"`
	CompanyName   string `json:"company_name"`
	PeriodStart   string `json:"period_start"`
	PeriodEnd     string `json:"period_end"`
	AccountsType  string `json:"accounts_type"`
}

// BuildAccountsPackage bundles the rendered accounts document into the zip
// package Companies House expects for an accounts filing: the iXBRL XHTML
// document plus a metadata sidecar describing the filing.
func BuildAccountsPackage(accountsHTML []byte, meta PackageMetadata) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	fw, err := zw.Create("accounts.html")
	if err != nil {
		return nil, fmt.Errorf("accounts package: create accounts entry: %w", err)
	}
	if _, err := fw.Write(accountsHTML); err != nil {
		return nil, fmt.Errorf("accounts package: write accounts entry: %w", err)
	}

	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("accounts package: marshal metadata: %w", err)
	}
	mw, err := zw.Create("metadata.json")
	if err != nil {
		return nil, fmt.Errorf("accounts package: create metadata entry: %w", err)
	}
	if _, err := mw.Write(metaJSON); err != nil {
		return nil, fmt.Errorf("accounts package: write metadata entry: %w", err)
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("accounts package: finalize zip: %w", err)
	}
	return buf.Bytes(), nil
}
