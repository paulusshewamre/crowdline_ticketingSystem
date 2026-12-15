package services

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"crowdline/backend/internal/dto"
)

func TestSanitizeSpreadsheetCellValue(t *testing.T) {
	t.Parallel()

	require.Equal(t, "", SanitizeSpreadsheetCellValue(""))
	require.Equal(t, "Addis Jazz", SanitizeSpreadsheetCellValue("Addis Jazz"))
	require.Equal(t, "'=CMD()", SanitizeSpreadsheetCellValue("=CMD()"))
	require.Equal(t, "'+SUM(A1:A2)", SanitizeSpreadsheetCellValue("+SUM(A1:A2)"))
	require.Equal(t, "'-1+1", SanitizeSpreadsheetCellValue("-1+1"))
	require.Equal(t, "'@SUM(1,1)", SanitizeSpreadsheetCellValue("@SUM(1,1)"))
	require.Equal(t, "'\tcmd", SanitizeSpreadsheetCellValue("\tcmd"))
	require.Equal(t, "'\rcmd", SanitizeSpreadsheetCellValue("\rcmd"))
	require.Equal(t, "' =HYPERLINK()", SanitizeSpreadsheetCellValue(" =HYPERLINK()"))
}

func TestRenderReportPDFAndXLSX(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 11, 23, 59, 59, 0, time.UTC)

	report := &dto.ReportResponse{
		ReportType:  dto.ReportTypeTransactions,
		Title:       "Transactions Report",
		GeneratedAt: now,
		Currency:    "ETB",
		Columns: []dto.ReportColumn{
			{Key: "order_number", Label: "Order #", Type: "text"},
			{Key: "event_name", Label: "Event", Type: "text"},
			{Key: "tickets", Label: "Qty", Type: "number"},
			{Key: "rate", Label: "Rate (%)", Type: "percent"},
			{Key: "gross_amount", Label: "Gross (ETB)", Type: "currency"},
			{Key: "created_at", Label: "Date", Type: "datetime"},
		},
		Rows: []map[string]any{
			{
				"order_number": "ORD-2026-0001",
				"event_name":   "=CMD() Addis Festival",
				"tickets":      int64(2),
				"rate":         "5.00",
				"gross_amount": "1500.00",
				"created_at":   now.Format(time.RFC3339),
			},
		},
		Summary: map[string]any{
			"total_orders":       int64(1),
			"gross_sales_amount": "1500.00",
		},
	}

	meta := ExportMetadata{
		ScopeLabel: "Abebe Events PLC",
		From:       &from,
		To:         &to,
	}

	pdfBytes, err := RenderReportPDF(report, meta)
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(pdfBytes, []byte("%PDF-")), "expected valid PDF header")
	require.Greater(t, len(pdfBytes), 500)

	xlsxBytes, err := RenderReportXLSX(report, meta)
	require.NoError(t, err)
	require.Greater(t, len(xlsxBytes), 500)

	wb, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	require.NoError(t, err)
	defer func() { _ = wb.Close() }()

	headerA4, err := wb.GetCellValue("Report", "A4")
	require.NoError(t, err)
	require.Equal(t, "Order #", headerA4)

	eventCell, err := wb.GetCellValue("Report", "B5")
	require.NoError(t, err)
	require.Equal(t, "'=CMD() Addis Festival", eventCell)

	qtyCell, err := wb.GetCellValue("Report", "C5")
	require.NoError(t, err)
	require.Equal(t, "2", qtyCell)

	grossCell, err := wb.GetCellValue("Report", "E5")
	require.NoError(t, err)
	require.Contains(t, grossCell, "1")
	require.Contains(t, grossCell, "500")
}

func TestReportExportFilenameSanitized(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	require.Equal(t, "crowdline-ticket-sales-2026-12-11.pdf", ReportExportFilename(dto.ReportTypeTicketSales, dto.ReportFormatPDF, ts))
	require.Equal(t, "crowdline-commissions-2026-12-11.xlsx", ReportExportFilename(dto.ReportTypeCommissions, dto.ReportFormatXLSX, ts))
	require.Equal(t, "crowdline-report-2026-12-11.pdf", ReportExportFilename(dto.ReportType("../.."), dto.ReportFormatPDF, ts))
}
