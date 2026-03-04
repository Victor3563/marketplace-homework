package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

const (
	errorCodeInternalError   = "INTERNAL_ERROR"
	errorCodeNotFound        = "NOT_FOUND"
	errorCodeProductNotFound = "PRODUCT_NOT_FOUND"
	errorCodeValidationError = "VALIDATION_ERROR"
)

type apiErrorResponse struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
}

type validationViolation struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type validationErrorDetails struct {
	Violations []validationViolation `json:"violations"`
}

type apiError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *apiError) Error() string { return e.Message }

func newValidationError(violations ...validationViolation) error {
	return &apiError{
		Status:  http.StatusBadRequest,
		Code:    errorCodeValidationError,
		Message: "Request validation failed",
		Details: validationErrorDetails{Violations: violations},
	}
}

func newInvalidBodyError() error {
	return newValidationError(validationViolation{
		Field:   "body",
		Message: "must be valid JSON and match the request schema",
	})
}

func newProductNotFoundError(id string) error {
	return newAPIError(http.StatusNotFound, errorCodeProductNotFound, "Product not found", map[string]any{"id": id})
}

func newAPIError(status int, code, message string, details any) error {
	return &apiError{Status: status, Code: code, Message: message, Details: details}
}

func apiErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}

	var appErr *apiError
	if errors.As(err, &appErr) {
		writeAPIError(c, appErr.Status, appErr.Code, appErr.Message, appErr.Details)
		return
	}

	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Code {
		case http.StatusBadRequest:
			writeAPIError(
				c,
				http.StatusBadRequest,
				errorCodeValidationError,
				"Request validation failed",
				validationErrorDetails{
					Violations: []validationViolation{
						{Field: "request", Message: fmt.Sprint(httpErr.Message)},
					},
				},
			)
		case http.StatusNotFound:
			writeAPIError(c, http.StatusNotFound, errorCodeNotFound, "Resource not found", nil)
		default:
			log.Printf("http error: %v", err)
			writeAPIError(c, httpErr.Code, errorCodeInternalError, "Internal server error", nil)
		}
		return
	}

	log.Printf("unexpected error: %v", err)
	writeAPIError(c, http.StatusInternalServerError, errorCodeInternalError, "Internal server error", nil)
}

func writeAPIError(c echo.Context, status int, code, message string, details any) {
	payload := apiErrorResponse{
		ErrorCode: code,
		Message:   message,
		Details:   details,
	}
	if writeErr := c.JSON(status, payload); writeErr != nil {
		log.Printf("write error response failed: %v", writeErr)
	}
}
