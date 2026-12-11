package dto

import (
	"strings"
	"time"
)

type ReportType string

const (
	ReportTypeOrganizers         ReportType = "organizers"
	ReportTypeEvents             ReportType = "events"
	ReportTypeTicketSales        ReportType = "ticket-sales"
	ReportTypeTransactions       ReportType = "transactions"
	ReportTypeRevenue            ReportType = "revenue"
	ReportTypeCommissions        ReportType = "commissions"
	ReportTypeTicketAvailability ReportType = "ticket-availability"
	ReportTypeEventPerformance   ReportType = "event-performance"
)

type ReportFormat string

const (
	ReportFormatJSON ReportFormat = "json"
	ReportFormatPDF  ReportFormat = "pdf"
	ReportFormatXLSX ReportFormat = "xlsx"
)

func ParseReportType(raw string) (ReportType, bool) {
	rt := ReportType(strings.ToLower(strings.TrimSpace(raw)))
	switch rt {
	case ReportTypeOrganizers,
		ReportTypeEvents,
		ReportTypeTicketSales,
		ReportTypeTransactions,
		ReportTypeRevenue,
		ReportTypeCommissions,
		ReportTypeTicketAvailability,
		ReportTypeEventPerformance:
		return rt, true
	default:
		return "", false
	}
}

func ReportDisplayTitle(rt ReportType) string {
	switch rt {
	case ReportTypeOrganizers:
		return "Organizers Report"
	case ReportTypeEvents:
		return "Events Report"
	case ReportTypeTicketSales:
		return "Ticket Sales Report"
	case ReportTypeTransactions:
		return "Transactions Report"
	case ReportTypeRevenue:
		return "Revenue Report"
	case ReportTypeCommissions:
		return "Commissions Report"
	case ReportTypeTicketAvailability:
		return "Ticket Availability Report"
	case ReportTypeEventPerformance:
		return "Event Performance Report"
	default:
		return "Report"
	}
}

func ParseReportFormat(raw string) (ReportFormat, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ReportFormatJSON, true
	}
	switch ReportFormat(s) {
	case ReportFormatJSON, ReportFormatPDF, ReportFormatXLSX:
		return ReportFormat(s), true
	default:
		return "", false
	}
}

type ReportQuery struct {
	From        string `form:"from"`
	To          string `form:"to"`
	OrganizerID string `form:"organizer_id"`
	EventID     string `form:"event_id"`
	Format      string `form:"format"`
	Page        int    `form:"page"`
	Limit       int    `form:"limit"`
}

type ReportColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

type ReportResponse struct {
	ReportType  ReportType       `json:"report_type"`
	Title       string           `json:"title"`
	GeneratedAt time.Time        `json:"generated_at"`
	Currency    string           `json:"currency"`
	Columns     []ReportColumn   `json:"columns"`
	Rows        []map[string]any `json:"rows"`
	Summary     map[string]any   `json:"summary,omitempty"`
}
