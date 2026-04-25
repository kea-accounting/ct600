package service

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"path/filepath"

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
