package middleware

import (
	"log"

	"github.com/gofiber/fiber/v2"
)

// ErrorHandler handles all errors in the application
func ErrorHandler(c *fiber.Ctx, err error) error {
	// Default status code
	code := fiber.StatusInternalServerError

	// Check if it's a Fiber error
	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
	}

	// Log error for debugging
	log.Printf("Error: %v, Code: %d, Path: %s, Method: %s", err, code, c.Path(), c.Method())

	// Create error response
	errorResponse := fiber.Map{
		"error": true,
		"message": err.Error(),
		"code": code,
		"path": c.Path(),
		"method": c.Method(),
	}

	// Add more details for development environment
	if code == fiber.StatusInternalServerError {
		errorResponse["message"] = "Internal Server Error"
		// In development, you might want to include stack trace
		// errorResponse["details"] = err.Error()
	}

	return c.Status(code).JSON(errorResponse)
}

// NotFoundHandler handles 404 errors
func NotFoundHandler(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
		"error": true,
		"message": "Route not found",
		"path": c.Path(),
		"method": c.Method(),
	})
}