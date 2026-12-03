package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"daftech/backend/internal/dto"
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
		"INTERNAL_SERVER_ERROR",
		"An unexpected error occurred",
		nil,
	)
}
