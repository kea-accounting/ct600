package service

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"math"
	"path/filepath"
	"strings"

	"kea-api/internal/models"
)

type Renderer struct {
	TemplatesDir string
}

func NewRenderer(dir string) *Renderer {
	return &Renderer{TemplatesDir: dir}
}

func (r *Renderer) GenerateIXBRL(data *models.CT600Data) (string, error) {
	// Parse the template
	tmplPath := filepath.Join(r.TemplatesDir, "frs105.xhtml")
	t, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}

	// Remove BOM if present. UTF-8 BOM is \xEF\xBB\xBF
	b := bytes.TrimPrefix(buf.Bytes(), []byte("\xef\xbb\xbf"))

	// Base64 encode the final raw bytes
	encoded := base64.StdEncoding.EncodeToString(b)
	return encoded, nil
}

// GenerateAccountsHTML renders the combined accounts/computations/CT600 HTML
// template using the supplied AccountsView and returns the rendered string.
func (r *Renderer) GenerateAccountsHTML(view *models.AccountsView) (string, error) {
	tmplPath := filepath.Join(r.TemplatesDir, "accounts.html")

	t, err := template.New("accounts.html").Funcs(accountsFuncMap()).ParseFiles(tmplPath)
	if err != nil {
		return "", fmt.Errorf("accounts template parse: %w", err)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, view); err != nil {
		return "", fmt.Errorf("accounts template execute: %w", err)
	}

	return buf.String(), nil
}

// accountsFuncMap returns the template.FuncMap used when rendering accounts.html.
func accountsFuncMap() template.FuncMap {
	return template.FuncMap{
		// commaNum formats a float64 as a comma-separated integer string,
		// e.g. 135506.0 → "135,506".  Negative values are prefixed with "-".
		"commaNum": func(n float64) string {
			negative := n < 0
			abs := int64(math.Round(math.Abs(n)))
			s := fmt.Sprintf("%d", abs)

			var b strings.Builder
			for i, ch := range s {
				if i > 0 && (len(s)-i)%3 == 0 {
					b.WriteByte(',')
				}
				b.WriteRune(ch)
			}
			if negative {
				return "-" + b.String()
			}
			return b.String()
		},
	}
}

