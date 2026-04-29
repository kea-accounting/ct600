package service

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kea-api/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptrFloat64Renderer(f float64) *float64 {
	return &f
}

func ptrInt(i int) *int {
	return &i
}

func ptrString(s string) *string {
	return &s
}

func ptrBool(b bool) *bool {
	return &b
}

func TestRenderer_GenerateAccountsHTML(t *testing.T) {
	// Create a dummy templates directory and accounts.html for testing
	tempDir, err := os.MkdirTemp("", "renderer-test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	tmplPath := filepath.Join(tempDir, "accounts.html")
	tmplContent := `<!DOCTYPE html><html><body><h1>{{.CompanyName}}</h1><p>{{renderAmount .PL.Turnover}}</p><p>{{renderBoxes .PL.Turnover 4}}</p></body></html>`
	err = os.WriteFile(tmplPath, []byte(tmplContent), 0644)
	require.NoError(t, err)

	renderer := NewRenderer(tempDir)

	t.Run("successfully renders HTML template with valid view data", func(t *testing.T) {
		view := &models.AccountsView{
			CompanyName: "Test Company Ltd",
			PL: models.PLView{
				Turnover: 1500.50,
			},
		}

		// Ensure CT600 normalization logic runs inside renderer
		assert.Nil(t, view.CT600)

		htmlOut, err := renderer.GenerateAccountsHTML(view)
		require.NoError(t, err)

		// Assert CT600 got initialized
		assert.NotNil(t, view.CT600)

		// Assert rendered HTML output contains expected values
		assert.Contains(t, htmlOut, "<h1>Test Company Ltd</h1>")
		assert.Contains(t, htmlOut, "<p>1500.50</p>")
		assert.Contains(t, htmlOut, "<span>1</span>")
		assert.Contains(t, htmlOut, "<span>5</span>")
		assert.Contains(t, htmlOut, "<span>0</span>") // Second 0 for 1500 since decimal is dropped in renderBoxes
	})

	t.Run("returns error on missing template file", func(t *testing.T) {
		badRenderer := NewRenderer("/non/existent/path")
		view := &models.AccountsView{}

		_, err := badRenderer.GenerateAccountsHTML(view)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accounts template parse")
	})
}

func TestRenderer_GenerateCHAccountsHTML(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "renderer-ch-test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	tmplPath := filepath.Join(tempDir, "ch_accounts.html")
	tmplContent := `<!DOCTYPE html><html><body><h1>{{.CompanyName}}</h1>{{if .IncludePL}}<p>PL</p>{{end}}<p>BS:{{formatAmount .BS.TotalNetAssets}}</p></body></html>`
	err = os.WriteFile(tmplPath, []byte(tmplContent), 0644)
	require.NoError(t, err)

	renderer := NewRenderer(tempDir)

	t.Run("renders CH accounts without P&L when IncludePL is false", func(t *testing.T) {
		view := &models.AccountsView{
			CompanyName: "Test Company Ltd",
			IncludePL:   false,
			BS:          models.BSView{TotalNetAssets: 50000},
		}

		htmlOut, err := renderer.GenerateCHAccountsHTML(view)
		require.NoError(t, err)

		assert.Contains(t, htmlOut, "<h1>Test Company Ltd</h1>")
		assert.NotContains(t, htmlOut, "<p>PL</p>")
		assert.Contains(t, htmlOut, "BS:50000.00")
	})

	t.Run("renders CH accounts with P&L when IncludePL is true", func(t *testing.T) {
		view := &models.AccountsView{
			CompanyName: "Test Company Ltd",
			IncludePL:   true,
			BS:          models.BSView{TotalNetAssets: 50000},
		}

		htmlOut, err := renderer.GenerateCHAccountsHTML(view)
		require.NoError(t, err)

		assert.Contains(t, htmlOut, "<h1>Test Company Ltd</h1>")
		assert.Contains(t, htmlOut, "<p>PL</p>")
	})

	t.Run("returns error on missing template file", func(t *testing.T) {
		badRenderer := NewRenderer("/non/existent/path")
		view := &models.AccountsView{}

		_, err := badRenderer.GenerateCHAccountsHTML(view)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ch_accounts template parse")
	})
}


func TestAccountsFuncMap(t *testing.T) {
	funcs := accountsFuncMap()

	t.Run("multiply", func(t *testing.T) {
		multiply := funcs["multiply"].(func(a, b *float64) float64)
		assert.Equal(t, float64(0), multiply(nil, ptrFloat64Renderer(5.0)))
		assert.Equal(t, float64(0), multiply(ptrFloat64Renderer(5.0), nil))
		assert.Equal(t, 25.0, multiply(ptrFloat64Renderer(5.0), ptrFloat64Renderer(5.0)))
	})

	t.Run("add", func(t *testing.T) {
		add := funcs["add"].(func(a, b float64) float64)
		assert.Equal(t, 10.0, add(4.5, 5.5))
	})

	t.Run("subtract", func(t *testing.T) {
		subtract := funcs["subtract"].(func(a float64, b interface{}) float64)
		assert.Equal(t, 5.0, subtract(10.0, 5.0))
		assert.Equal(t, 5.0, subtract(10.0, ptrFloat64Renderer(5.0)))
		assert.Equal(t, 10.0, subtract(10.0, (*float64)(nil)))
		assert.Equal(t, 10.0, subtract(10.0, "invalid"))
	})

	t.Run("formatAmount", func(t *testing.T) {
		formatAmount := funcs["formatAmount"].(func(val float64) string)
		assert.Equal(t, "10.50", formatAmount(10.5))
		assert.Equal(t, "0.00", formatAmount(0.0))
	})

	t.Run("renderAmount", func(t *testing.T) {
		renderAmount := funcs["renderAmount"].(func(val *float64) string)
		assert.Equal(t, "", renderAmount(nil))
		assert.Equal(t, "10.50", renderAmount(ptrFloat64Renderer(10.5)))
	})

	t.Run("renderNumber", func(t *testing.T) {
		renderNumber := funcs["renderNumber"].(func(val *int) string)
		assert.Equal(t, "", renderNumber(nil))
		assert.Equal(t, "10", renderNumber(ptrInt(10)))
	})

	t.Run("renderBoxes", func(t *testing.T) {
		renderBoxes := funcs["renderBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		// Nil values
		assert.Equal(t, template.HTML(emptyBoxes(3)), renderBoxes(nil, 3))
		assert.Equal(t, template.HTML(emptyBoxes(3)), renderBoxes((*float64)(nil), 3))
		assert.Equal(t, template.HTML(emptyBoxes(3)), renderBoxes((*int)(nil), 3))
		assert.Equal(t, template.HTML(emptyBoxes(3)), renderBoxes((*string)(nil), 3))
		assert.Equal(t, template.HTML(emptyBoxes(3)), renderBoxes((*bool)(nil), 3))

		// Float values (should be rounded and drop decimal)
		html := string(renderBoxes(ptrFloat64Renderer(123.45), 4))
		assert.Equal(t, 4, strings.Count(html, "<div"))
		assert.Contains(t, html, "<span>1</span>")
		assert.Contains(t, html, "<span>2</span>")
		assert.Contains(t, html, "<span>3</span>")

		// Int values
		html = string(renderBoxes(ptrInt(45), 3))
		assert.Contains(t, html, "<span></span>") // padding
		assert.Contains(t, html, "<span>4</span>")
		assert.Contains(t, html, "<span>5</span>")

		// String values
		html = string(renderBoxes(ptrString("HI"), 3))
		assert.Contains(t, html, "<span>H</span>")
		assert.Contains(t, html, "<span>I</span>")

		// Bool values
		html = string(renderBoxes(ptrBool(true), 1))
		assert.Contains(t, html, "<span>X</span>")
		html = string(renderBoxes(ptrBool(false), 1))
		assert.Contains(t, html, "<span></span>")
	})

	t.Run("renderDateBoxes", func(t *testing.T) {
		renderDateBoxes := funcs["renderDateBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		// Nil checks
		assert.Equal(t, template.HTML(emptyBoxes(8)), renderDateBoxes(nil, 8))
		assert.Equal(t, template.HTML(emptyBoxes(8)), renderDateBoxes((*string)(nil), 8))

		// ISO Date Parsing
		html := string(renderDateBoxes(ptrString("2023-12-31"), 8))
		assert.Equal(t, 8, strings.Count(html, "<div"))
		assert.Contains(t, html, ">3<")
		assert.Contains(t, html, ">1<")
		assert.Contains(t, html, ">1<")
		assert.Contains(t, html, ">2<")
		assert.Contains(t, html, ">2<")
		assert.Contains(t, html, ">0<")
		assert.Contains(t, html, ">2<")
		assert.Contains(t, html, ">3<")

		// Fallback Parsing
		html = string(renderDateBoxes("31/12/2023", 8))
		assert.Contains(t, html, ">3<")
	})

	t.Run("renderBoxesLeft", func(t *testing.T) {
		renderBoxesLeft := funcs["renderBoxesLeft"].(func(val interface{}, numBoxes int) template.HTML)

		assert.Equal(t, template.HTML(emptyBoxesLeft(3)), renderBoxesLeft(nil, 3))

		html := string(renderBoxesLeft("AB", 4))
		assert.Equal(t, 4, strings.Count(html, "<div"))

		// Order matters for left boxes
		lines := strings.Split(strings.TrimSpace(html), "\n")
		assert.Contains(t, lines[0], "<span>A</span>")
		assert.Contains(t, lines[1], "<span>B</span>")
		assert.Contains(t, lines[2], "<span></span>")
	})

	t.Run("renderCheckbox", func(t *testing.T) {
		renderCheckbox := funcs["renderCheckbox"].(func(val interface{}) string)

		assert.Equal(t, "", renderCheckbox(nil))
		assert.Equal(t, "X", renderCheckbox(ptrBool(true)))
		assert.Equal(t, "", renderCheckbox(ptrBool(false)))
		assert.Equal(t, "X", renderCheckbox(ptrFloat64Renderer(1.0)))
		assert.Equal(t, "", renderCheckbox(ptrFloat64Renderer(0.0)))
		assert.Equal(t, "", renderCheckbox("invalid"))
	})

	t.Run("commaNum", func(t *testing.T) {
		commaNum := funcs["commaNum"].(func(n float64) string)

		assert.Equal(t, "1,000", commaNum(1000.0))
		assert.Equal(t, "1,000,000", commaNum(1000000.0))
		assert.Equal(t, "100", commaNum(100.0))
		assert.Equal(t, "-1,500", commaNum(-1500.0))
	})
}
