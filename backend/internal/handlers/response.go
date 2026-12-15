package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
)

func RespondSuccess(
	c *gin.Context,
	status int,
	data any,
) {
	c.JSON(status, dto.SuccessResponse{
		Data: data,
	})
}

func RespondSuccessWithPagination(
	c *gin.Context,
	status int,
	data any,
	pagination dto.Pagination,
) {
	c.JSON(status, dto.SuccessResponse{
		Data:       data,
		Pagination: &pagination,
	})
}

func RespondError(
	c *gin.Context,
	status int,
	code string,
	message string,
	details any,
) {
	c.JSON(status, dto.ErrorResponse{
		Error: dto.ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
		RequestID: c.GetString("request_id"),
	})
}

func RespondInternalError(c *gin.Context) {
	RespondError(
		c,
		http.StatusInternalServerError,
		"INTERNAL_ERROR",
		"An unexpected error occurred",
		nil,
	)
}

// RespondDomainError maps sentinel and structured domain errors to standard HTTP error envelopes (§9.3).
func RespondDomainError(c *gin.Context, err error) {
	if err == nil {
		RespondInternalError(c)
		return
	}

	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		RespondError(c, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds the maximum allowed size", nil)
		return
	}

	var domErr *domain.Error
	hasDomErr := errors.As(err, &domErr)

	status, defaultCode, defaultMsg := mapSentinelToHTTP(err)
	if status == http.StatusInternalServerError {
		RespondInternalError(c)
		return
	}

	code := defaultCode
	msg := defaultMsg
	var details any
	if hasDomErr {
		if domErr.Code != "" {
			code = domErr.Code
		}
		if domErr.Message != "" {
			msg = domErr.Message
		}
		details = domErr.Details
	}

	RespondError(c, status, code, msg, details)
}

func mapSentinelToHTTP(err error) (int, string, string) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required or invalid"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND", "The requested resource was not found"
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "CONFLICT", "The request conflicts with the current state of the resource"
	case errors.Is(err, domain.ErrInsufficientInventory):
		return http.StatusConflict, "INSUFFICIENT_INVENTORY", "Requested quantity exceeds available ticket inventory"
	case errors.Is(err, domain.ErrInvalidStateTransition):
		return http.StatusConflict, "INVALID_STATE_TRANSITION", "The requested state transition is not permitted"
	case errors.Is(err, domain.ErrValidation):
		return http.StatusBadRequest, "VALIDATION_ERROR", "The request payload or parameters are invalid"
	case errors.Is(err, domain.ErrSemanticRule):
		return http.StatusUnprocessableEntity, "SEMANTIC_RULE_VIOLATION", "The request violates a business rule"
	case errors.Is(err, domain.ErrTooManyRequests):
		return http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests; please try again later"
	case errors.Is(err, domain.ErrPayloadTooLarge):
		return http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds the maximum allowed size"
	case errors.Is(err, domain.ErrUnsupportedMediaType):
		return http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "The uploaded file type is not supported"
	case errors.Is(err, domain.ErrBadGateway):
		return http.StatusBadGateway, "BAD_GATEWAY", "Upstream payment provider request failed"
	case errors.Is(err, domain.ErrGatewayTimeout):
		return http.StatusGatewayTimeout, "GATEWAY_TIMEOUT", "Upstream payment provider timed out"
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred"
	}
}
