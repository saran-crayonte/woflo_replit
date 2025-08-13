package middleware

import (
	"strings"
	"woflo/config"
	"woflo/database"
	"woflo/models"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AuthMiddleware validates JWT tokens from either Authorization header or cookies
func AuthMiddleware(c *fiber.Ctx) error {
	var tokenString string

	// Try to get token from Authorization header first
	authHeader := c.Get("Authorization")
	if authHeader != "" {
		// Extract token from "Bearer <token>"
		if !strings.HasPrefix(authHeader, "Bearer ") {
			authHeader = "Bearer " + authHeader
		}
		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) == 2 && tokenParts[0] == "Bearer" {
			tokenString = tokenParts[1]
		}
	}

	// If no token in header, try to get from cookie
	if tokenString == "" {
		tokenString = c.Cookies("access_token")
	}

	// If still no token, return error
	if tokenString == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Authorization required. No valid token found in header or cookies.",
		})
	}

	// Parse and validate token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fiber.NewError(401, "Invalid signing method")
		}
		return []byte(config.AppConfig.JWTSecret), nil
	})

	if err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error":   "Invalid token",
			"details": err.Error(),
		})
	}

	if !token.Valid {
		return c.Status(401).JSON(fiber.Map{
			"error": "Token is not valid",
		})
	}

	// Extract claims
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid token claims",
		})
	}

	// Validate token type
	tokenType, ok := claims["type"].(string)
	if !ok || tokenType != "access" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid token type",
		})
	}

	// Extract user ID
	userIDStr, ok := claims["user_id"].(string)
	if !ok {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid user ID in token",
		})
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Check if session exists and is valid
	db := database.GetDB()
	var session models.UserSession
	if err := db.Where("user_id = ? AND token = ? AND is_active = true", userID, tokenString).First(&session).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(401).JSON(fiber.Map{
				"error": "Session not found or expired",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to validate session",
		})
	}

	// Check if session is expired
	if session.IsExpired() {
		// Invalidate expired session
		db.Model(&session).Update("is_active", false)
		return c.Status(401).JSON(fiber.Map{
			"error": "Session expired",
		})
	}

	// Check if user exists and is active
	var user models.User
	if err := db.Where("id = ? AND status = 'active'", userID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(401).JSON(fiber.Map{
				"error": "User not found or inactive",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to validate user",
		})
	}

	// Set user context
	c.Locals("userID", userID.String())
	c.Locals("user", user)
	c.Locals("token", tokenString)

	return c.Next()
}

// OptionalAuthMiddleware validates JWT tokens from header or cookies but doesn't require them
func OptionalAuthMiddleware(c *fiber.Ctx) error {
	var tokenString string

	// Try to get token from Authorization header first
	authHeader := c.Get("Authorization")
	if authHeader != "" {
		// Extract token from "Bearer <token>"
		if !strings.HasPrefix(authHeader, "Bearer ") {
			authHeader = "Bearer " + authHeader
		}
		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) == 2 && tokenParts[0] == "Bearer" {
			tokenString = tokenParts[1]
		}
	}

	// If no token in header, try to get from cookie
	if tokenString == "" {
		tokenString = c.Cookies("access_token")
	}

	// If still no token, continue without authentication
	if tokenString == "" {
		return c.Next()
	}

	// Try to validate the token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fiber.NewError(401, "Invalid signing method")
		}
		return []byte(config.AppConfig.JWTSecret), nil
	})

	if err == nil && token.Valid {
		claims, ok := token.Claims.(jwt.MapClaims)
		if ok {
			if userIDStr, ok := claims["user_id"].(string); ok {
				if userID, err := uuid.Parse(userIDStr); err == nil {
					// Check if user exists and is active
					db := database.GetDB()
					var user models.User
					if err := db.Where("id = ? AND status = 'active'", userID).First(&user).Error; err == nil {
						c.Locals("userID", userID.String())
						c.Locals("user", user)
						c.Locals("token", tokenString)
					}
				}
			}
		}
	}

	return c.Next()
}

// RequireUserType checks if the user has one of the required user types
func RequireUserType(allowedTypes ...models.UserType) fiber.Handler {
	return func(c *fiber.Ctx) error {
		user, ok := c.Locals("user").(models.User)
		if !ok {
			return c.Status(401).JSON(fiber.Map{
				"error": "User context not found",
			})
		}

		// Check if user's type is in the allowed types
		for _, allowedType := range allowedTypes {
			if user.UserType == allowedType {
				return c.Next()
			}
		}

		return c.Status(403).JSON(fiber.Map{
			"error": "Insufficient permissions. Required user type: " + string(user.UserType),
		})
	}
}

// AdminMiddleware checks if user has admin or developer privileges
func AdminMiddleware(c *fiber.Ctx) error {
	user, ok := c.Locals("user").(models.User)
	if !ok {
		return c.Status(401).JSON(fiber.Map{
			"error": "User context not found",
		})
	}

	// Check if user is admin or developer
	if user.UserType != models.UserTypeAdmin && user.UserType != models.UserTypeDeveloper {
		return c.Status(403).JSON(fiber.Map{
			"error": "Admin or developer privileges required",
		})
	}

	return c.Next()
}

// PermissionMiddleware checks if user has specific permission
// This can be used in combination with user types for fine-grained access control
// Example: router.Get("/admin", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), adminHandler)
// Example: router.Get("/super-admin", middleware.RequireUserType(models.UserTypeAdmin), superAdminHandler)
//
// func PermissionMiddleware(requiredPermission string) fiber.Handler {
// 	return func(c *fiber.Ctx) error {
// 		user, ok := c.Locals("user").(models.User)
// 		if !ok {
// 			return c.Status(401).JSON(fiber.Map{
// 				"error": "User context not found",
// 			})
// 		}
//
// 		// Load user role if not already loaded
// 		if user.Role == nil {
// 			db := database.GetDB()
// 			if err := db.Preload("Role").First(&user, user.ID).Error; err != nil {
// 				return c.Status(500).JSON(fiber.Map{
// 					"error": "Failed to load user role",
// 				})
// 			}
// 		}
//
// 		if user.Role == nil {
// 			return c.Status(403).JSON(fiber.Map{
// 				"error": "User has no assigned role",
// 			})
// 		}
//
//		// Check permissions
//		hasPermission := false
//		for _, role := range user.Role {
//			for _, permission := range role.Permissions {
//				if permission == requiredPermission || permission == "admin" || permission == "super_admin" {
//					hasPermission = true
//					break
//				}
//			}
//		}
//
//		if !hasPermission {
//			return c.Status(403).JSON(fiber.Map{
//				"error":    "Insufficient permissions",
//				"required": requiredPermission,
//			})
//		}
//
//		return c.Next()
//	}
//}
