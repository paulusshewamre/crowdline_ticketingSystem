package services

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/skip2/go-qrcode"

	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

var unicodeFontCandidates = []string{
	"/usr/share/fonts/google-noto/NotoSans-Regular.ttf",
	"/usr/share/fonts/google-noto-ethiopic/NotoSansEthiopic-Regular.ttf",
	"/usr/share/fonts/noto/NotoSans-Regular.ttf",
	"/usr/share/fonts/noto-ethiopic/NotoSansEthiopic-Regular.ttf",
	"/usr/share/fonts/google-droid-sans-fonts/DroidSansEthiopic-Regular.ttf",
	"/usr/share/fonts/google-droid-sans-fonts/DroidSansFallbackFull.ttf",
	"/usr/share/fonts/adwaita-sans-fonts/AdwaitaSans-Regular.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	"/usr/share/fonts/dejavu/DejaVuSans.ttf",
}

func findUnicodeTTFFont() string {
	for _, p := range unicodeFontCandidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	matches, _ := filepath.Glob("/usr/share/fonts/**/*Noto*.ttf")
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && !info.IsDir() {
			return m
		}
	}
	return ""
}

// RenderTicketPassPDF builds an electronic ticket PDF containing a high-contrast QR code
// and event/ticket pass details. Uses an embedded Unicode TTF font when available so
// non-ASCII scripts (such as Amharic/Ethiopic) render accurately.
func RenderTicketPassPDF(rec *repositories.TicketSummaryRecord) ([]byte, error) {
	if rec == nil {
		return nil, fmt.Errorf("ticket record is nil")
	}

	qrPNG, err := qrcode.Encode(rec.Ticket.QRPayload, qrcode.Medium, 280)
	if err != nil {
		return nil, fmt.Errorf("generate ticket QR PNG: %w", err)
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.AddPage()

	fontFamily := "Helvetica"
	if ttfPath := findUnicodeTTFFont(); ttfPath != "" {
		pdf.AddUTF8Font("PassUnicode", "", ttfPath)
		if !pdf.Err() {
			fontFamily = "PassUnicode"
		} else {
			pdf.ClearError()
		}
	}

	// Header banner (#0F2A4A)
	pdf.SetFillColor(15, 42, 74)
	pdf.Rect(18, 18, 174, 28, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont(fontFamily, "", 15)
	pdf.SetXY(24, 24)
	pdf.CellFormat(160, 8, "CROWDLINE ELECTRONIC TICKET PASS", "", 1, "L", false, 0, "")

	pdf.SetFont(fontFamily, "", 10)
	pdf.SetXY(24, 33)
	pdf.CellFormat(160, 6, fmt.Sprintf("Ticket #: %s   |   Status: %s", rec.Ticket.TicketNumber, rec.Ticket.Status), "", 0, "L", false, 0, "")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetY(56)

	pdf.SetFont(fontFamily, "", 14)
	pdf.MultiCell(174, 8, rec.EventName, "", "L", false)
	pdf.Ln(2)

	pdf.SetFont(fontFamily, "", 11)
	pdf.CellFormat(42, 7, "Location:", "", 0, "L", false, 0, "")
	pdf.MultiCell(132, 7, rec.EventLocation, "", "L", false)

	pdf.CellFormat(42, 7, "Event Date:", "", 0, "L", false, 0, "")
	pdf.CellFormat(132, 7, rec.EventStartDate.UTC().Format(time.RFC1123), "", 1, "L", false, 0, "")

	pdf.CellFormat(42, 7, "Category:", "", 0, "L", false, 0, "")
	pdf.CellFormat(132, 7, fmt.Sprintf("%s (#%d)", rec.TicketCategory, rec.Ticket.TicketSequence), "", 1, "L", false, 0, "")

	pdf.CellFormat(42, 7, "Price:", "", 0, "L", false, 0, "")
	pdf.CellFormat(132, 7, fmt.Sprintf("%s %s", rec.UnitPrice, rec.Currency), "", 1, "L", false, 0, "")

	pdf.CellFormat(42, 7, "Order Ref:", "", 0, "L", false, 0, "")
	pdf.CellFormat(132, 7, rec.OrderNumber, "", 1, "L", false, 0, "")

	if rec.Ticket.Status == models.TicketStatusUsed {
		pdf.Ln(4)
		pdf.SetTextColor(146, 64, 14)
		pdf.SetFont(fontFamily, "", 10.5)
		pdf.MultiCell(174, 7, "NOTICE: This ticket has already been scanned/used for entrance.", "", "L", false)
		pdf.SetTextColor(15, 23, 42)
	}

	// QR Code block (display ticket number label only; never print signed QR payload as plain text)
	qrY := pdf.GetY() + 8
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(68, qrY, 74, 74, "D")

	imgName := "qr-" + rec.Ticket.TicketNumber + ".png"
	opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
	pdf.RegisterImageReader(imgName, "PNG", bytes.NewReader(qrPNG))
	pdf.ImageOptions(imgName, 73, qrY+5, 64, 64, false, opt, 0, "")

	pdf.SetY(qrY + 78)
	pdf.SetFont(fontFamily, "", 10)
	pdf.SetTextColor(71, 85, 105)
	pdf.MultiCell(174, 6, rec.Ticket.TicketNumber, "", "C", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("render ticket PDF: %w", err)
	}
	return buf.Bytes(), nil
}
