package repositories

import (
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"crowdline/backend/internal/domain"
)

func translatePGError(err error, conflictCode, conflictMsg string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.NewError(domain.ErrConflict, conflictCode, conflictMsg, nil)
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.NewError(domain.ErrConflict, conflictCode, conflictMsg, nil)
	}
	return err
}

func translateEventPGError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			switch pgErr.ConstraintName {
			case "uq_ticket_categories_event_name":
				return domain.NewError(
					domain.ErrConflict,
					"DUPLICATE_TICKET_CATEGORY",
					"A ticket category with this name already exists for this event",
					nil,
				)
			case "uq_reservation_items_reservation_category":
				return domain.NewError(
					domain.ErrConflict,
					"DUPLICATE_RESERVATION_CATEGORY",
					"Duplicate ticket category in reservation",
					nil,
				)
			case "uq_event_images_primary":
				return domain.NewError(
					domain.ErrConflict,
					"PRIMARY_IMAGE_CONFLICT",
					"Only one primary promotional image is permitted per event",
					nil,
				)
			case "orders_reservation_id_key":
				return domain.NewError(
					domain.ErrConflict,
					"RESERVATION_ALREADY_CHECKED_OUT",
					"An order has already been created for this reservation",
					nil,
				)
			case "orders_order_number_key":
				return domain.NewError(
					domain.ErrConflict,
					"DUPLICATE_ORDER_NUMBER",
					"Order number conflict; please retry",
					nil,
				)
			case "uq_payments_order_idempotency":
				return domain.NewError(
					domain.ErrConflict,
					"IDEMPOTENCY_KEY_CONFLICT",
					"Payment idempotency key already used for this order",
					nil,
				)
			case "uq_payments_one_pending_per_order":
				return domain.NewError(
					domain.ErrConflict,
					"PAYMENT_ALREADY_IN_PROGRESS",
					"A payment attempt is already pending for this order",
					nil,
				)
			case "uq_payments_one_success_per_order":
				return domain.NewError(
					domain.ErrConflict,
					"ORDER_ALREADY_PAID",
					"This order already has a confirmed successful payment",
					nil,
				)
			case "uq_payments_provider_ref":
				return domain.NewError(
					domain.ErrConflict,
					"DUPLICATE_PROVIDER_REFERENCE",
					"Provider payment reference already exists",
					nil,
				)
			case "tickets_ticket_number_key", "tickets_qr_payload_key", "tickets_qr_token_hash_key", "uq_tickets_order_item_sequence":
				return domain.NewError(
					domain.ErrConflict,
					"DUPLICATE_TICKET",
					"Ticket identifier or sequence conflict; please retry",
					nil,
				)
			case "commission_records_order_id_key":
				return domain.NewError(
					domain.ErrConflict,
					"COMMISSION_ALREADY_RECORDED",
					"A commission record already exists for this order",
					nil,
				)
			default:
				return domain.NewError(
					domain.ErrConflict,
					"CONFLICT",
					"A conflicting resource already exists",
					nil,
				)
			}

		case "23514":
			switch {
			case pgErr.ConstraintName == "chk_ticket_categories_capacity":
				return domain.NewError(
					domain.ErrConflict,
					"INSUFFICIENT_INVENTORY",
					"Total ticket quantity cannot be less than already sold and reserved tickets",
					nil,
				)
			case strings.Contains(pgErr.Message, "exceeds event capacity") ||
				pgErr.ConstraintName == "enforce_event_capacity":
				return domain.NewError(
					domain.ErrConflict,
					"CAPACITY_EXCEEDED",
					"Total allocated tickets across categories cannot exceed event capacity",
					nil,
				)
			case pgErr.ConstraintName == "events_end_date_check" || pgErr.ConstraintName == "events_check":
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_DATE_RANGE",
					"End date must be on or after start date",
					nil,
				)
			case pgErr.ConstraintName == "chk_commission_amounts":
				return domain.NewError(
					domain.ErrValidation,
					"COMMISSION_AMOUNT_MISMATCH",
					"Commission and organizer net amounts must sum to gross amount",
					nil,
				)
			default:
				return domain.NewError(
					domain.ErrValidation,
					"CHECK_CONSTRAINT_VIOLATION",
					"Submitted values violate domain constraints",
					nil,
				)
			}

		case "23503":
			if pgErr.ConstraintName == "reservation_items_ticket_category_id_fkey" ||
				pgErr.ConstraintName == "order_items_ticket_category_id_fkey" {
				return domain.NewError(
					domain.ErrConflict,
					"CATEGORY_IN_USE",
					"Ticket category has historical reservations or orders and must be deactivated instead of deleted",
					nil,
				)
			}
		}
	}

	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.NewError(
			domain.ErrConflict,
			"CONFLICT",
			"A conflicting resource already exists",
			nil,
		)
	}

	return err
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(s)
}

// normalizePagination clamps defaults and guards (page - 1) * limit against integer overflow.
func normalizePagination(rawPage, rawLimit int) (page int, limit int, offset int, err error) {
	page = rawPage
	if page < 1 {
		page = 1
	}

	limit = rawLimit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	if page-1 > math.MaxInt/limit {
		return 0, 0, 0, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page number exceeds maximum supported pagination offset",
			nil,
		)
	}

	return page, limit, (page - 1) * limit, nil
}
