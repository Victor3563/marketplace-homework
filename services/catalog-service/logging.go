package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type requestLogEntry struct {
	RequestID   string `json:"request_id"`
	Method      string `json:"method"`
	Endpoint    string `json:"endpoint"`
	StatusCode  int    `json:"status_code"`
	DurationMS  int64  `json:"duration_ms"`
	UserID      any    `json:"user_id"`
	Timestamp   string `json:"timestamp"`
	RequestBody any    `json:"request_body,omitempty"`
}

func requestLoggingMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		requestID := strings.TrimSpace(c.Request().Header.Get(echo.HeaderXRequestID))
		if requestID == "" {
			requestID = uuid.New().String()
		}
		c.Response().Header().Set(echo.HeaderXRequestID, requestID)

		var requestBody any
		if shouldLogRequestBody(c.Request().Method) {
			requestBody = captureRequestBody(c)
		}

		start := time.Now().UTC()
		err := next(c)
		if err != nil {
			c.Error(err)
		}

		status := c.Response().Status
		if status == 0 {
			status = http.StatusOK
		}

			entry := requestLogEntry{
				RequestID:   requestID,
				Method:      c.Request().Method,
				Endpoint:    requestPath(c),
				StatusCode:  status,
				DurationMS:  time.Since(start).Milliseconds(),
				UserID:      c.Get("user_id"),
				Timestamp:   start.Format(time.RFC3339),
				RequestBody: requestBody,
			}
		writeLogEntry(entry)
		return nil
	}
}

func shouldLogRequestBody(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func captureRequestBody(c echo.Context) any {
	if c.Request().Body == nil {
		return nil
	}

	rawBody, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return nil
	}
	c.Request().Body = io.NopCloser(bytes.NewReader(rawBody))
	if len(rawBody) == 0 {
		return nil
	}

	var payload any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return string(rawBody)
	}
	return sanitizeLogValue(payload)
}

func sanitizeLogValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			if isSensitiveField(key) {
				result[key] = "***"
				continue
			}
			result[key] = sanitizeLogValue(nested)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for i := range typed {
			result[i] = sanitizeLogValue(typed[i])
		}
		return result
	default:
		return value
	}
}

func isSensitiveField(field string) bool {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "password":
		return true
	default:
		return false
	}
}

func requestPath(c echo.Context) string {
	if c.Path() != "" {
		return c.Path()
	}
	return c.Request().URL.Path
}

func writeLogEntry(entry requestLogEntry) {
	data, err := json.Marshal(entry)
	if err != nil {
		log.Printf("{\"request_id\":\"%s\",\"message\":\"failed to marshal request log\"}", entry.RequestID)
		return
	}
	log.Print(string(data))
}
