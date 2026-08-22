package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"kea-api/internal/service"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_HandlePreviewCHAccounts(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "preview-ch-test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	tmplPath := filepath.Join(tempDir, "ch_accounts.html")
	err = os.WriteFile(tmplPath, []byte(`<!DOCTYPE html><html><body><h1>{{.CompanyName}}</h1>{{if .IncludePL}}<p>PL included</p>{{end}}</body></html>`), 0644)
	require.NoError(t, err)

	apiHandler := &API{
		Renderer: service.NewRenderer(tempDir),
	}

	t.Run("successfully generates CH accounts preview with P&L", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/preview/ch-accounts", nil)
		rec := httptest.NewRecorder()

		apiHandler.HandlePreviewCHAccounts(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "<h1>Acme Widgets Limited</h1>")
		assert.Contains(t, rec.Body.String(), "<p>PL included</p>")
		assert.Equal(t, "application/xhtml+xml; charset=utf-8", rec.Header().Get("Content-Type"))
	})

	t.Run("excludes P&L when include_pl=false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/preview/ch-accounts?include_pl=false", nil)
		rec := httptest.NewRecorder()

		apiHandler.HandlePreviewCHAccounts(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "<h1>Acme Widgets Limited</h1>")
		assert.NotContains(t, rec.Body.String(), "<p>PL included</p>")
	})

	t.Run("handles renderer errors gracefully", func(t *testing.T) {
		badApi := &API{
			Renderer: service.NewRenderer("/non/existent/path"),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/preview/ch-accounts", nil)
		rec := httptest.NewRecorder()

		badApi.HandlePreviewCHAccounts(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "template render error")
	})
}

func Test_HandlePreviewAccounts(t *testing.T) {
	// Create dummy template dir
	tempDir, err := os.MkdirTemp("", "preview-test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	tmplPath := filepath.Join(tempDir, "accounts.html")
	err = os.WriteFile(tmplPath, []byte(`<!DOCTYPE html><html><body><h1>{{.CompanyName}}</h1></body></html>`), 0644)
	require.NoError(t, err)

	apiHandler := &API{
		Renderer: service.NewRenderer(tempDir),
	}

	t.Run("successfully generates preview HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/preview/accounts", nil)
		rec := httptest.NewRecorder()

		apiHandler.HandlePreviewAccounts(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "<h1>Acme Widgets Limited</h1>")
		assert.Equal(t, "application/xhtml+xml; charset=utf-8", rec.Header().Get("Content-Type"))
	})

	t.Run("handles renderer errors gracefully", func(t *testing.T) {
		badApi := &API{
			Renderer: service.NewRenderer("/non/existent/path"),
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/preview/accounts", nil)
		rec := httptest.NewRecorder()

		badApi.HandlePreviewAccounts(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "template render error")
	})
}
