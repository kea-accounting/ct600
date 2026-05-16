package service

import (
	"encoding/base64"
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

		assert.Nil(t, view.CT600)

		htmlOut, err := renderer.GenerateAccountsHTML(view)
		require.NoError(t, err)

		assert.NotNil(t, view.CT600)

		assert.Contains(t, htmlOut, "<h1>Test Company Ltd</h1>")
		assert.Contains(t, htmlOut, "<p>1500.50</p>")
		assert.Contains(t, htmlOut, "<span>1</span>")
		assert.Contains(t, htmlOut, "<span>5</span>")
		assert.Contains(t, htmlOut, "<span>0</span>")
	})

	t.Run("returns error on missing template file", func(t *testing.T) {
		badRenderer := NewRenderer("/non/existent/path")
		view := &models.AccountsView{}

		_, err := badRenderer.GenerateAccountsHTML(view)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accounts template parse")
	})
}

func TestRenderer_GenerateIXBRL(t *testing.T) {
	t.Run("successfully renders iXBRL template and base64 encodes", func(t *testing.T) {
		tempDir, err := os.MkdirTemp("", "ixbrl-test")
		require.NoError(t, err)
		defer os.RemoveAll(tempDir)

		tmplPath := filepath.Join(tempDir, "frs105.xhtml")
		tmplContent := `<?xml version="1.0"?><html><body><company>{{if .CompanyInfo}}{{if .CompanyInfo.CompanyName}}{{.CompanyInfo.CompanyName}}{{end}}{{end}}</company></body></html>`
		err = os.WriteFile(tmplPath, []byte(tmplContent), 0644)
		require.NoError(t, err)

		renderer := NewRenderer(tempDir)
		companyName := "Test Company"
		data := &models.CT600Data{
			CompanyInfo: &models.CompanyInfo{CompanyName: &companyName},
		}

		result, err := renderer.GenerateIXBRL(data)
		require.NoError(t, err)
		assert.NotEmpty(t, result)

		// Verify it's valid base64
		decoded, err := base64.StdEncoding.DecodeString(result)
		require.NoError(t, err)
		assert.Contains(t, string(decoded), "<company>Test Company</company>")
	})

	t.Run("returns error when template file not found", func(t *testing.T) {
		renderer := NewRenderer("/non/existent/path")
		data := &models.CT600Data{}

		_, err := renderer.GenerateIXBRL(data)
		require.Error(t, err)
	})

	t.Run("returns error when template has syntax error", func(t *testing.T) {
		tempDir, err := os.MkdirTemp("", "ixbrl-bad-test")
		require.NoError(t, err)
		defer os.RemoveAll(tempDir)

		tmplPath := filepath.Join(tempDir, "frs105.xhtml")
		tmplContent := `{{.BadSyntax`
		err = os.WriteFile(tmplPath, []byte(tmplContent), 0644)
		require.NoError(t, err)

		renderer := NewRenderer(tempDir)
		data := &models.CT600Data{}

		_, err = renderer.GenerateIXBRL(data)
		require.Error(t, err)
	})

	t.Run("removes BOM from output", func(t *testing.T) {
		tempDir, err := os.MkdirTemp("", "ixbrl-bom-test")
		require.NoError(t, err)
		defer os.RemoveAll(tempDir)

		tmplPath := filepath.Join(tempDir, "frs105.xhtml")
		bomContent := "\xef\xbb\xbf<?xml version=\"1.0\"?><html><body>test</body></html>"
		err = os.WriteFile(tmplPath, []byte(bomContent), 0644)
		require.NoError(t, err)

		renderer := NewRenderer(tempDir)
		data := &models.CT600Data{}

		result, err := renderer.GenerateIXBRL(data)
		require.NoError(t, err)

		decoded, err := base64.StdEncoding.DecodeString(result)
		require.NoError(t, err)
		assert.NotContains(t, string(decoded), "\xef\xbb\xbf")
	})

	t.Run("handles nil CT600Data fields gracefully", func(t *testing.T) {
		tempDir, err := os.MkdirTemp("", "ixbrl-nil-test")
		require.NoError(t, err)
		defer os.RemoveAll(tempDir)

		tmplPath := filepath.Join(tempDir, "frs105.xhtml")
		tmplContent := `<html><body>empty</body></html>`
		err = os.WriteFile(tmplPath, []byte(tmplContent), 0644)
		require.NoError(t, err)

		renderer := NewRenderer(tempDir)
		data := &models.CT600Data{}

		result, err := renderer.GenerateIXBRL(data)
		require.NoError(t, err)
		assert.NotEmpty(t, result)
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

	t.Run("renderCurrencyBoxes", func(t *testing.T) {
		renderCurrencyBoxes := funcs["renderCurrencyBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		html := string(renderCurrencyBoxes(12345.67, 10))
		assert.Contains(t, html, "&#163;")
		assert.Contains(t, html, "<strong class=\"input-box-dot \">.</strong>")

		// Nil value
		html = string(renderCurrencyBoxes(nil, 8))
		assert.Equal(t, 8, strings.Count(html, "<div"))
	})

	t.Run("renderCurrencyBoxesWithDecimals", func(t *testing.T) {
		renderCurrencyBoxesWithDecimals := funcs["renderCurrencyBoxesWithDecimals"].(func(val interface{}, numBoxes int) template.HTML)

		html := string(renderCurrencyBoxesWithDecimals(12345.67, 10))
		assert.Contains(t, html, "&#163;")
		assert.Contains(t, html, "no-decimals")

		// Too few boxes returns empty boxes
		html = string(renderCurrencyBoxesWithDecimals(100, 2))
		assert.Equal(t, 2, strings.Count(html, "<div"))
	})

	t.Run("renderCurrencyBoxesNoDecimals", func(t *testing.T) {
		renderCurrencyBoxesNoDecimals := funcs["renderCurrencyBoxesNoDecimals"].(func(val interface{}, numBoxes int, fieldNum string) template.HTML)

		html := string(renderCurrencyBoxesNoDecimals(5000, 5, "145"))
		assert.Contains(t, html, "&#163;")
		assert.Contains(t, html, "145")

		// Zero boxes
		html = string(renderCurrencyBoxesNoDecimals(100, 0, ""))
		assert.Empty(t, html)
	})

	t.Run("renderText", func(t *testing.T) {
		renderText := funcs["renderText"].(func(val interface{}) string)

		assert.Equal(t, "", renderText(nil))
		assert.Equal(t, "hello", renderText("hello"))
		assert.Equal(t, "world", renderText(ptrString("world")))
		assert.Equal(t, "", renderText(123))
	})

	t.Run("renderBoxes with value exceeding numBoxes", func(t *testing.T) {
		renderBoxes := funcs["renderBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		html := string(renderBoxes("123456789", 4))
		assert.Equal(t, 4, strings.Count(html, "<div"))
		assert.Contains(t, html, "<span>6</span>")
		assert.Contains(t, html, "<span>7</span>")
		assert.Contains(t, html, "<span>8</span>")
		assert.Contains(t, html, "<span>9</span>")
	})

	t.Run("renderBoxes with non-pointer types", func(t *testing.T) {
		renderBoxes := funcs["renderBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		html := string(renderBoxes(float64(123), 5))
		assert.Contains(t, html, "<span>1</span>")

		html = string(renderBoxes(int(45), 3))
		assert.Contains(t, html, "<span>4</span>")

		html = string(renderBoxes("AB", 3))
		assert.Contains(t, html, "<span>A</span>")

		html = string(renderBoxes(true, 1))
		assert.Contains(t, html, "<span>X</span>")

		html = string(renderBoxes(false, 1))
		assert.Contains(t, html, "<span></span>")
	})

	t.Run("renderDateBoxes with non-string value", func(t *testing.T) {
		renderDateBoxes := funcs["renderDateBoxes"].(func(val interface{}, numBoxes int) template.HTML)

		html := string(renderDateBoxes(123, 8))
		assert.Equal(t, 8, strings.Count(html, "<div"))
	})
}
