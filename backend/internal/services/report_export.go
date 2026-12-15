package services

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"

	"crowdline/backend/internal/dto"
)

// ExportMetadata provides contextual report headers for PDF and Excel downloads.
type ExportMetadata struct {
	ScopeLabel string
	From       *time.Time
	To         *time.Time
}

// SanitizeSpreadsheetCellValue neutralizes spreadsheet formula injection (CSV/XLSX)
// by prefixing a single quote when a cell value begins with =, +, -, @, tab, or CR.
func SanitizeSpreadsheetCellValue(raw string) string {
	if raw == "" {
		return ""
	}
	trimmedLeft := strings.TrimLeft(raw, " ")
	first := raw[0]
	var trimmedFirst byte
	if trimmedLeft != "" {
		trimmedFirst = trimmedLeft[0]
	}
	for _, ch := range []byte{first, trimmedFirst} {
		switch ch {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + raw
		}
	}
	return raw
}

// ReportExportFilename returns a sanitized ASCII attachment filename safe for Content-Disposition.
func ReportExportFilename(rt dto.ReportType, format dto.ReportFormat, generatedAt time.Time) string {
	slug := strings.ToLower(strings.TrimSpace(string(rt)))
	var b strings.Builder
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			b.WriteByte(c)
		}
	}
	cleanSlug := b.String()
	if cleanSlug == "" {
		cleanSlug = "report"
	}
	ext := "pdf"
	if format == dto.ReportFormatXLSX {
		ext = "xlsx"
	}
	return fmt.Sprintf("crowdline-%s-%s.%s", cleanSlug, generatedAt.UTC().Format("2006-01-02"), ext)
}

func formatDateRangeLabel(meta ExportMetadata) string {
	fromStr := "Beginning"
	if meta.From != nil {
		fromStr = meta.From.UTC().Format("2006-01-02")
	}
	toStr := "Present"
	if meta.To != nil {
		toStr = meta.To.UTC().Format("2006-01-02")
	}
	if meta.From == nil && meta.To == nil {
		return "All Time"
	}
	return fromStr + " to " + toStr
}

func stringifyReportValue(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case time.Time:
		return v.UTC().Format("2006-01-02 15:04")
	case *time.Time:
		if v == nil {
			return ""
		}
		return v.UTC().Format("2006-01-02 15:04")
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(val)
	}
}

func formatPDFCellValue(col dto.ReportColumn, raw any) string {
	s := stringifyReportValue(raw)
	switch col.Type {
	case "datetime":
		if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return parsed.UTC().Format("2006-01-02 15:04")
		}
		if parsed, err := time.Parse(time.RFC3339, s); err == nil {
			return parsed.UTC().Format("2006-01-02 15:04")
		}
	case "percent":
		if s != "" && !strings.HasSuffix(s, "%") {
			return s + "%"
		}
	}
	return s
}

func parseInt64Value(val any) (int64, bool) {
	switch v := val.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

// RenderReportXLSX builds an Excel (.xlsx) workbook for any SRS report with typed numeric cells
// and formula-injection neutralization on text cells (DEC-01, DEC-16).
func RenderReportXLSX(report *dto.ReportResponse, meta ExportMetadata) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("report is nil")
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Report"
	defaultSheet := f.GetSheetName(0)
	if defaultSheet != sheet {
		if err := f.SetSheetName(defaultSheet, sheet); err != nil {
			return nil, fmt.Errorf("rename worksheet: %w", err)
		}
	}

	titleStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 13, Color: "0F2A4A"},
	})
	if err != nil {
		return nil, err
	}
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"0F2A4A"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "left"},
	})
	if err != nil {
		return nil, err
	}
	currencyStyle, err := f.NewStyle(&excelize.Style{
		NumFmt:    4, // #,##0.00
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	if err != nil {
		return nil, err
	}
	numberStyle, err := f.NewStyle(&excelize.Style{
		NumFmt:    3, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	if err != nil {
		return nil, err
	}
	percentStyle, err := f.NewStyle(&excelize.Style{
		NumFmt:    2, // 0.00
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	if err != nil {
		return nil, err
	}

	scope := strings.TrimSpace(meta.ScopeLabel)
	if scope == "" {
		scope = "Platform"
	}

	_ = f.SetCellValue(sheet, "A1", SanitizeSpreadsheetCellValue("CROWDLINE — "+report.Title))
	_ = f.SetCellStyle(sheet, "A1", "A1", titleStyle)
	_ = f.SetCellValue(sheet, "A2", SanitizeSpreadsheetCellValue("Scope: "+scope))
	_ = f.SetCellValue(sheet, "B2", SanitizeSpreadsheetCellValue("Date Range: "+formatDateRangeLabel(meta)))
	_ = f.SetCellValue(sheet, "C2", SanitizeSpreadsheetCellValue("Currency: "+report.Currency))
	_ = f.SetCellValue(sheet, "D2", SanitizeSpreadsheetCellValue("Generated (UTC): "+report.GeneratedAt.UTC().Format("2006-01-02 15:04:05")))

	colWidths := make([]int, len(report.Columns))
	const headerRow = 4

	for ci, col := range report.Columns {
		cell, _ := excelize.CoordinatesToCellName(ci+1, headerRow)
		_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(col.Label))
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
		colWidths[ci] = utf8.RuneCountInString(col.Label) + 4
	}

	for ri, rowMap := range report.Rows {
		excelRow := headerRow + 1 + ri
		for ci, col := range report.Columns {
			cell, _ := excelize.CoordinatesToCellName(ci+1, excelRow)
			raw := rowMap[col.Key]

			switch col.Type {
			case "number":
				if n, ok := parseInt64Value(raw); ok {
					_ = f.SetCellValue(sheet, cell, n)
					_ = f.SetCellStyle(sheet, cell, cell, numberStyle)
				} else {
					_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(stringifyReportValue(raw)))
				}
			case "currency":
				decStr := strings.TrimSpace(stringifyReportValue(raw))
				if dec, parseErr := dto.ParseDecimalAmount(decStr); parseErr == nil {
					_ = f.SetCellFloat(sheet, cell, float64(dec.Cents)/100.0, 2, 64)
					_ = f.SetCellStyle(sheet, cell, cell, currencyStyle)
				} else {
					_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(decStr))
				}
			case "percent":
				pctStr := strings.TrimSuffix(strings.TrimSpace(stringifyReportValue(raw)), "%")
				if bps, parseErr := dto.ParseRateBasisPoints(pctStr); parseErr == nil {
					_ = f.SetCellFloat(sheet, cell, float64(bps)/100.0, 2, 64)
					_ = f.SetCellStyle(sheet, cell, cell, percentStyle)
				} else {
					_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(pctStr))
				}
			case "datetime":
				formatted := formatPDFCellValue(col, raw)
				_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(formatted))
			default:
				_ = f.SetCellValue(sheet, cell, SanitizeSpreadsheetCellValue(stringifyReportValue(raw)))
			}

			valLen := utf8.RuneCountInString(stringifyReportValue(raw)) + 4
			if valLen > colWidths[ci] {
				colWidths[ci] = valLen
			}
		}
	}

	// Summary footer block
	if len(report.Summary) > 0 {
		sumRowStart := headerRow + len(report.Rows) + 2
		sumHdrCell, _ := excelize.CoordinatesToCellName(1, sumRowStart)
		_ = f.SetCellValue(sheet, sumHdrCell, "Summary Totals")
		_ = f.SetCellStyle(sheet, sumHdrCell, sumHdrCell, titleStyle)

		keys := make([]string, 0, len(report.Summary))
		for k := range report.Summary {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for idx, k := range keys {
			r := sumRowStart + 1 + idx
			kCell, _ := excelize.CoordinatesToCellName(1, r)
			vCell, _ := excelize.CoordinatesToCellName(2, r)
			label := strings.ReplaceAll(strings.ToUpper(k[:1])+k[1:], "_", " ")
			_ = f.SetCellValue(sheet, kCell, SanitizeSpreadsheetCellValue(label))
			rawVal := report.Summary[k]
			if n, ok := parseInt64Value(rawVal); ok {
				_ = f.SetCellValue(sheet, vCell, n)
				_ = f.SetCellStyle(sheet, vCell, vCell, numberStyle)
			} else if dec, parseErr := dto.ParseDecimalAmount(stringifyReportValue(rawVal)); parseErr == nil {
				_ = f.SetCellFloat(sheet, vCell, float64(dec.Cents)/100.0, 2, 64)
				_ = f.SetCellStyle(sheet, vCell, vCell, currencyStyle)
			} else {
				_ = f.SetCellValue(sheet, vCell, SanitizeSpreadsheetCellValue(stringifyReportValue(rawVal)))
			}
		}
	}

	for ci, w := range colWidths {
		colName, _ := excelize.ColumnNumberToName(ci + 1)
		width := float64(w)
		if width < 14 {
			width = 14
		}
		if width > 38 {
			width = 38
		}
		_ = f.SetColWidth(sheet, colName, colName, width)
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("write xlsx workbook: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderReportPDF builds a landscape A4 tabular PDF for any SRS report (DEC-01, DEC-16).
func RenderReportPDF(report *dto.ReportResponse, meta ExportMetadata) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("report is nil")
	}

	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 14)

	fontFamily := "Helvetica"
	if ttfPath := findUnicodeTTFFont(); ttfPath != "" {
		pdf.AddUTF8Font("ReportUnicode", "", ttfPath)
		if !pdf.Err() {
			fontFamily = "ReportUnicode"
		} else {
			pdf.ClearError()
		}
	}

	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-10)
		pdf.SetFont(fontFamily, "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, fmt.Sprintf("Crowdline Event Ticketing Management System · Currency: %s · Page %d/{nb}", report.Currency, pdf.PageNo()), "", 0, "C", false, 0, "")
	})

	pdf.AddPage()

	// Banner
	const pageContentWidth = 273.0
	pdf.SetFillColor(15, 42, 74)
	pdf.Rect(12, 12, pageContentWidth, 22, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont(fontFamily, "", 14)
	pdf.SetXY(16, 15)
	pdf.CellFormat(200, 7, "CROWDLINE · "+report.Title, "", 0, "L", false, 0, "")

	scope := strings.TrimSpace(meta.ScopeLabel)
	if scope == "" {
		scope = "Platform"
	}
	pdf.SetFont(fontFamily, "", 9)
	pdf.SetXY(16, 23)
	pdf.CellFormat(pageContentWidth-8, 6, fmt.Sprintf("Scope: %s   |   Date Range: %s   |   Currency: %s   |   Generated: %s UTC",
		scope, formatDateRangeLabel(meta), report.Currency, report.GeneratedAt.UTC().Format("2006-01-02 15:04")), "", 1, "L", false, 0, "")

	pdf.SetY(38)

	colCount := len(report.Columns)
	if colCount == 0 {
		pdf.SetTextColor(15, 23, 42)
		pdf.SetFont(fontFamily, "", 10)
		pdf.CellFormat(pageContentWidth, 8, "No report columns defined.", "", 1, "L", false, 0, "")
		var emptyBuf bytes.Buffer
		if err := pdf.Output(&emptyBuf); err != nil {
			return nil, err
		}
		return emptyBuf.Bytes(), nil
	}

	colWidths := computePDFColumnWidths(report.Columns, pageContentWidth)

	drawTableHeader := func() {
		pdf.SetFillColor(241, 245, 249)
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetTextColor(15, 23, 42)
		pdf.SetFont(fontFamily, "", 8)
		for i, col := range report.Columns {
			align := "L"
			if col.Type == "number" || col.Type == "currency" || col.Type == "percent" {
				align = "R"
			}
			pdf.CellFormat(colWidths[i], 7, truncateRunes(col.Label, 24), "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)
	}

	drawTableHeader()

	pdf.SetFont(fontFamily, "", 8)
	pdf.SetTextColor(30, 41, 59)
	pdf.SetDrawColor(226, 232, 240)

	if len(report.Rows) == 0 {
		pdf.CellFormat(pageContentWidth, 10, "No records matched the selected report filters.", "1", 1, "C", false, 0, "")
	} else {
		for idx, row := range report.Rows {
			if pdf.GetY() > 186 {
				pdf.AddPage()
				drawTableHeader()
				pdf.SetFont(fontFamily, "", 8)
				pdf.SetTextColor(30, 41, 59)
				pdf.SetDrawColor(226, 232, 240)
			}
			fill := idx%2 == 1
			if fill {
				pdf.SetFillColor(248, 250, 252)
			}
			for i, col := range report.Columns {
				align := "L"
				if col.Type == "number" || col.Type == "currency" || col.Type == "percent" {
					align = "R"
				}
				valStr := formatPDFCellValue(col, row[col.Key])
				maxChars := int(colWidths[i] / 1.8)
				if maxChars < 10 {
					maxChars = 10
				}
				pdf.CellFormat(colWidths[i], 6.5, truncateRunes(valStr, maxChars), "1", 0, align, fill, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	if len(report.Summary) > 0 {
		if pdf.GetY() > 165 {
			pdf.AddPage()
		}
		pdf.Ln(5)
		pdf.SetFont(fontFamily, "", 10)
		pdf.SetTextColor(15, 42, 74)
		pdf.CellFormat(pageContentWidth, 7, "Summary Totals", "", 1, "L", false, 0, "")

		keys := make([]string, 0, len(report.Summary))
		for k := range report.Summary {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		pdf.SetFont(fontFamily, "", 8.5)
		pdf.SetTextColor(30, 41, 59)
		pdf.SetDrawColor(203, 213, 225)
		for _, k := range keys {
			label := strings.ReplaceAll(strings.ToUpper(k[:1])+k[1:], "_", " ")
			val := stringifyReportValue(report.Summary[k])
			pdf.CellFormat(85, 6.5, label, "1", 0, "L", true, 0, "")
			pdf.CellFormat(60, 6.5, val, "1", 1, "R", false, 0, "")
		}
	}

	if pdf.Err() {
		return nil, fmt.Errorf("render report PDF: %w", pdf.Error())
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("output report PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func computePDFColumnWidths(cols []dto.ReportColumn, totalWidth float64) []float64 {
	weights := make([]float64, len(cols))
	var sum float64
	for i, col := range cols {
		w := 1.0
		switch col.Type {
		case "text":
			w = 1.45
		case "datetime":
			w = 1.15
		case "currency":
			w = 1.05
		case "number", "percent":
			w = 0.85
		}
		weights[i] = w
		sum += w
	}
	out := make([]float64, len(cols))
	for i, w := range weights {
		out[i] = (w / sum) * totalWidth
	}
	return out
}

func truncateRunes(s string, max int) string {
	if max <= 3 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-3]) + "..."
}
