package service

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kea-api/internal/models"
)

type Renderer struct {
	TemplatesDir string
}

func NewRenderer(dir string) *Renderer {
	return &Renderer{TemplatesDir: dir}
}

// prepare fills in the view fields the templates require but callers should not
// have to know about, so a view built by hand cannot render an invalid document.
//
// The computation taxonomy in particular has to be derived here rather than
// left to the caller: the templates emit it as both the ct-comp XML namespace
// and the computation's schemaRef, and an unset value renders as an empty
// namespace and an empty href — which HMRC rejects outright and which fails
// XBRL validation. Deriving it from the accounting period end date, which the
// view always carries, removes the chance of that happening.
func (r *Renderer) prepare(view *models.AccountsView) {
	if view.CT600 == nil {
		view.CT600 = &models.CT600Data{}
	}
	view.CT600.Normalize()

	tax := models.ComputationTaxonomyFor(view.Dates.PeriodEnd)
	view.CompTaxonomyNamespace = tax.Namespace
	view.CompTaxonomyEntryPoint = tax.EntryPoint
}

func (r *Renderer) GenerateAllHtml(view *models.AccountsView) (string, error) {
	tmplFiles := []string{
		filepath.Join(r.TemplatesDir, "all.html"),
		filepath.Join(r.TemplatesDir, "css_section.html"),
		filepath.Join(r.TemplatesDir, "accounts_section.html"),
		filepath.Join(r.TemplatesDir, "computations_section.html"),
		filepath.Join(r.TemplatesDir, "ct600_section.html"),
	}

	t, err := template.New("all.html").Funcs(accountsFuncMap()).ParseFiles(tmplFiles...)
	if err != nil {
		return "", fmt.Errorf("accounts template parse: %w", err)
	}

	r.prepare(view)

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "all.html", view); err != nil {
		return "", fmt.Errorf("accounts template execute: %w", err)
	}

	return buf.String(), nil
}

func (r *Renderer) GenerateAccountsHtml(view *models.AccountsView) (string, error) {
	tmplFiles := []string{
		filepath.Join(r.TemplatesDir, "accounts.html"),
		filepath.Join(r.TemplatesDir, "css_section.html"),
		filepath.Join(r.TemplatesDir, "accounts_section.html"),
	}

	t, err := template.New("accounts.html").Funcs(accountsFuncMap()).ParseFiles(tmplFiles...)
	if err != nil {
		return "", fmt.Errorf("accounts template parse: %w", err)
	}

	r.prepare(view)

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "accounts.html", view); err != nil {
		return "", fmt.Errorf("accounts template execute: %w", err)
	}

	return buf.String(), nil
}

func (r *Renderer) GenerateComputationsHtml(view *models.AccountsView) (string, error) {
	tmplFiles := []string{
		filepath.Join(r.TemplatesDir, "computations.html"),
		filepath.Join(r.TemplatesDir, "css_section.html"),
		filepath.Join(r.TemplatesDir, "computations_section.html"),
		filepath.Join(r.TemplatesDir, "ct600_section.html"),
	}

	t, err := template.New("computations.html").Funcs(accountsFuncMap()).ParseFiles(tmplFiles...)
	if err != nil {
		return "", fmt.Errorf("computations template parse: %w", err)
	}

	r.prepare(view)

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "computations.html", view); err != nil {
		return "", fmt.Errorf("computations template execute: %w", err)
	}

	return buf.String(), nil
}

func (r *Renderer) GenerateCT600Html(view *models.AccountsView) (string, error) {
	tmplFiles := []string{
		filepath.Join(r.TemplatesDir, "ct600.html"),
		filepath.Join(r.TemplatesDir, "css_section.html"),
		filepath.Join(r.TemplatesDir, "ct600_section.html"),
	}

	t, err := template.New("ct600.html").Funcs(accountsFuncMap()).ParseFiles(tmplFiles...)
	if err != nil {
		return "", fmt.Errorf("ct600 template parse: %w", err)
	}

	r.prepare(view)

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "ct600.html", view); err != nil {
		return "", fmt.Errorf("ct600 template execute: %w", err)
	}

	return buf.String(), nil
}

func accountsFuncMap() template.FuncMap {
	return template.FuncMap{
		"multiply": func(a, b *float64) float64 {
			if a == nil || b == nil {
				return 0
			}
			return (*a) * (*b)
		},
		"add": func(a, b float64) float64 {
			return a + b
		},
		"subtract": func(a float64, b interface{}) float64 {
			switch v := b.(type) {
			case float64:
				return a - v
			case *float64:
				if v == nil {
					return a
				}
				return a - *v
			default:
				return a
			}
		},
		"formatAmount": func(val float64) string {
			return fmt.Sprintf("%.2f", val)
		},
		"renderAmount": func(val *float64) string {
			if val == nil {
				return ""
			}
			return fmt.Sprintf("%.2f", *val)
		},
		"renderRoundedAmount": func(val *float64) string {
			if val == nil {
				return ""
			}
			return fmt.Sprintf("%.0f", *val)
		},
		"renderNumber": func(val *int) string {
			if val == nil {
				return ""
			}
			return fmt.Sprintf("%d", *val)
		},
		// commaNum formats a float64 as a comma-separated integer string,
		// e.g. 135506.0 → "135,506".  Negative values are prefixed with "-".

		// renderBoxes returns a series of <div class="input-box">...</div> elements
		// for right-aligned numbers or strings.
		"renderBoxes": func(val interface{}, numBoxes int) template.HTML {
			if val == nil {
				return template.HTML(emptyBoxes(numBoxes))
			}

			var s string
			switch v := val.(type) {
			case *float64:
				if v == nil {
					return template.HTML(emptyBoxes(numBoxes))
				}
				s = fmt.Sprintf("%.0f", *v)
			case float64:
				s = fmt.Sprintf("%.0f", v)
			case *int:
				if v == nil {
					return template.HTML(emptyBoxes(numBoxes))
				}
				s = fmt.Sprintf("%d", *v)
			case int:
				s = fmt.Sprintf("%d", v)
			case *string:
				if v == nil {
					return template.HTML(emptyBoxes(numBoxes))
				}
				s = *v
			case string:
				s = v
			case *bool:
				if v == nil {
					return template.HTML(emptyBoxes(numBoxes))
				}
				if *v {
					s = "X"
				} else {
					s = ""
				}
			case bool:
				if v {
					s = "X"
				} else {
					s = ""
				}
			default:
				s = fmt.Sprintf("%v", val)
			}

			chars := []rune(s)
			if len(chars) > numBoxes {
				chars = chars[len(chars)-numBoxes:]
			}

			padding := numBoxes - len(chars)
			var builder strings.Builder

			for i := 0; i < numBoxes; i++ {
				charVal := ""
				if i >= padding {
					charVal = string(chars[i-padding])
				}

				builder.WriteString("<div class=\"input-box input-box--digit-width\"><span>")
				builder.WriteString(template.HTMLEscapeString(charVal))
				builder.WriteString("</span></div>\n")
			}

			return template.HTML(builder.String())
		},

		// renderDateBoxes parses an ISO date (or fallback) and renders exactly DDMMYYYY
		"renderDateBoxes": func(val interface{}, numBoxes int) template.HTML {
			if val == nil {
				return template.HTML(emptyBoxes(numBoxes))
			}

			var s string
			switch v := val.(type) {
			case *string:
				if v == nil {
					return template.HTML(emptyBoxes(numBoxes))
				}
				s = *v
			case string:
				s = v
			default:
				s = fmt.Sprintf("%v", val)
			}

			// Try to parse the date as ISO format first (YYYY-MM-DD)
			t, err := time.Parse("2006-01-02", s)
			var formatted string
			if err == nil {
				formatted = t.Format("02012006") // DDMMYYYY
			} else {
				// Fallback: Just strip all non-numeric characters
				var sb strings.Builder
				for _, ch := range s {
					if ch >= '0' && ch <= '9' {
						sb.WriteRune(ch)
					}
				}
				formatted = sb.String()
			}

			chars := []rune(formatted)
			if len(chars) > numBoxes {
				chars = chars[len(chars)-numBoxes:]
			}

			padding := numBoxes - len(chars)
			var builder strings.Builder

			for i := 0; i < numBoxes; i++ {
				charVal := ""
				if i >= padding {
					charVal = string(chars[i-padding])
				}
				builder.WriteString(fmt.Sprintf("<div class=\"input-box\">%s</div>", charVal))
			}

			return template.HTML(builder.String())
		},
		"renderBoxesLeft": func(val interface{}, numBoxes int) template.HTML {
			if val == nil {
				return template.HTML(emptyBoxesLeft(numBoxes))
			}

			var s string
			switch v := val.(type) {
			case *string:
				if v == nil {
					return template.HTML(emptyBoxesLeft(numBoxes))
				}
				s = *v
			case string:
				s = v
			default:
				s = fmt.Sprintf("%v", val)
			}

			chars := []rune(s)

			var builder strings.Builder
			for i := 0; i < numBoxes; i++ {
				charVal := ""
				if i < len(chars) {
					charVal = string(chars[i])
				}
				builder.WriteString("<div class=\"input-box input-box--digit-width\"><span>")
				builder.WriteString(template.HTMLEscapeString(charVal))
				builder.WriteString("</span></div>\n")
			}

			return template.HTML(builder.String())
		},
		"renderCheckbox": func(val interface{}) string {
			if val == nil {
				return ""
			}
			switch v := val.(type) {
			case *bool:
				if v != nil && *v {
					return "X"
				}
			case bool:
				if v {
					return "X"
				}
			case *float64:
				if v != nil && *v != 0 {
					return "X"
				}
			case float64:
				if v != 0 {
					return "X"
				}
			}
			return ""
		},
		"renderText": func(val interface{}) string {
			if val == nil {
				return ""
			}
			switch v := val.(type) {
			case *string:
				if v != nil {
					return *v
				}
			case string:
				return v
			}
			return ""
		},
		"renderCurrencyBoxes": func(val interface{}, numBoxes int) template.HTML {
			if numBoxes < 4 {
				return template.HTML(emptyBoxes(numBoxes))
			}

			integerBoxes := numBoxes - 3 // one pound box + dot + two decimals
			intPart, _ := splitNumericParts(val)

			builder := strings.Builder{}
			builder.WriteString("<div class=\"input-box input-box--digit-width input-box--disabled\"><span>&#163;</span></div>\n")
			builder.WriteString(renderAlignedDigitBoxes(intPart, integerBoxes))
			builder.WriteString("<strong class=\"input-box-dot \">.</strong>\n")
			builder.WriteString("<div class=\"input-box input-box--digit-width input-box--disabled \"><span>0</span></div>\n")
			builder.WriteString("<div class=\"input-box input-box--digit-width input-box--disabled \"><span>0</span></div>\n")

			return template.HTML(builder.String())
		},
		"renderCurrencyBoxesNoDecimals": func(val interface{}, numBoxes int, fieldNum string) template.HTML {
			if numBoxes < 1 {
				return template.HTML("")
			}

			intPart, _ := splitNumericParts(val)

			builder := strings.Builder{}
			if fieldNum != "" {
				builder.WriteString(fmt.Sprintf("<div class=\"input-box-number input-box-number--default\"><span>%s</span></div>\n", fieldNum))
			}
			builder.WriteString("<div class=\"input-box input-box--digit-width input-box--disabled\"><span>&#163;</span></div>\n")
			builder.WriteString(renderAlignedDigitBoxes(intPart, numBoxes))

			return template.HTML(builder.String())
		},
		"renderCurrencyBoxesWithDecimals": func(val interface{}, numBoxes int) template.HTML {
			if numBoxes < 4 {
				return template.HTML(emptyBoxes(numBoxes))
			}

			integerBoxes := numBoxes - 3 // one pound box + dot + two decimals
			intPart, decPart := splitNumericParts(val)

			if len(decPart) > 2 {
				decPart = decPart[:2]
			}
			for len(decPart) < 2 {
				decPart += " "
			}

			builder := strings.Builder{}
			builder.WriteString("<div class=\"input-box input-box--digit-width input-box--disabled\"><span>&#163;</span></div>\n")
			builder.WriteString(renderAlignedDigitBoxes(intPart, integerBoxes))
			builder.WriteString("<strong class=\"input-box-dot no-decimals\">.</strong>\n")

			for _, ch := range decPart {
				if ch == ' ' {
					builder.WriteString("<div class=\"input-box input-box--digit-width \"><span>&#160;</span></div>\n")
					continue
				}
				builder.WriteString("<div class=\"input-box input-box--digit-width \"><span>")
				builder.WriteRune(ch)
				builder.WriteString("</span></div>\n")
			}

			return template.HTML(builder.String())
		},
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

func splitNumericParts(val interface{}) (string, string) {
	if val == nil {
		return "", ""
	}

	format := func(s string) (string, string) {
		s = strings.TrimSpace(s)
		s = strings.ReplaceAll(s, ",", "")
		s = strings.ReplaceAll(s, "£", "")
		s = strings.ReplaceAll(s, "&pound;", "")
		s = strings.ReplaceAll(s, "&#163;", "")
		s = strings.ReplaceAll(s, " ", "")
		if s == "<nil>" || s == "nil" || s == "<no value>" {
			return "", ""
		}

		// Keep only characters meaningful for numeric rendering.
		var filtered strings.Builder
		for i, ch := range s {
			if (ch >= '0' && ch <= '9') || ch == '.' || (ch == '-' && i == 0) {
				filtered.WriteRune(ch)
			}
		}
		s = filtered.String()

		if s == "" {
			return "", ""
		}

		negative := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")

		parts := strings.SplitN(s, ".", 2)
		intPart := parts[0]
		decPart := ""
		if len(parts) == 2 {
			decPart = parts[1]
		}

		intPart = strings.TrimLeft(intPart, "0")
		if intPart == "" {
			intPart = "0"
		}

		if negative {
			intPart = "-" + intPart
		}

		return intPart, decPart
	}

	switch v := val.(type) {
	case *float64:
		if v == nil {
			return "", ""
		}
		return format(strconv.FormatFloat(*v, 'f', 2, 64))
	case float64:
		return format(strconv.FormatFloat(v, 'f', 2, 64))
	case *int:
		if v == nil {
			return "", ""
		}
		return format(strconv.Itoa(*v))
	case int:
		return format(strconv.Itoa(v))
	case *string:
		if v == nil {
			return "", ""
		}
		return format(*v)
	case string:
		return format(v)
	default:
		return format(fmt.Sprintf("%v", val))
	}
}

func renderAlignedDigitBoxes(value string, numBoxes int) string {
	chars := []rune(value)
	if len(chars) > numBoxes {
		chars = chars[len(chars)-numBoxes:]
	}

	padding := numBoxes - len(chars)
	builder := strings.Builder{}

	for i := 0; i < numBoxes; i++ {
		charVal := "\u00a0"
		if i >= padding {
			charVal = string(chars[i-padding])
		}

		builder.WriteString("<div class=\"input-box input-box--digit-width \"><span>")
		builder.WriteString(template.HTMLEscapeString(charVal))
		builder.WriteString("</span></div>\n")
	}

	return builder.String()
}

func emptyBoxes(numBoxes int) string {
	var builder strings.Builder
	for i := 0; i < numBoxes; i++ {
		builder.WriteString("<div class=\"input-box input-box--digit-width\"><span></span></div>\n")
	}
	return builder.String()
}

func emptyBoxesLeft(numBoxes int) string {
	var builder strings.Builder
	for i := 0; i < numBoxes; i++ {
		builder.WriteString("<div class=\"input-box input-box--digit-width\"><span></span></div>\n")
	}
	return builder.String()
}
