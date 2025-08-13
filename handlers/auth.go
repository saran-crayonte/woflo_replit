package handlers

import (
	"fmt"
	"log"
	_ "strings"
	"time"
	"woflo/config"
	"woflo/database"
	"woflo/models"
	"woflo/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthHandler handles authentication-related operations
// Frontend usage: Used in App.tsx for user authentication and session management
type AuthHandler struct {
	db *gorm.DB
}

func NewAuthHandler() *AuthHandler {
	return &AuthHandler{
		db: database.GetDB(),
	}
}

// RegisterRequest represents user registration data
type RegisterRequest struct {
	Name             string         `json:"name" validate:"required,min=2,max=100"`
	Email            string         `json:"email" validate:"required,email"`
	GeneratePassword bool           `json:"generate_password" default:"false"`
	Password         string         `json:"password"`
	ConfirmPassword  string         `json:"confirm_password"`
	EmployeeID       string         `json:"employee_id,omitempty"`
	ManagerID        *string        `json:"manager_id,omitempty"`
	DepartmentID     *string        `json:"department_id,omitempty"`
	RoleIDs          pq.StringArray `json:"role_ids,omitempty"`
}

// LoginRequest represents user login data
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// AuthResponse represents authentication response
type AuthResponse struct {
	User         *models.User `json:"user"`
	Token        string       `json:"token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresAt    time.Time    `json:"expires_at"`
}

// Register creates a new user account
// POST /api/auth/register
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Check if user already exists
	var existingUser models.User
	if err := h.db.Where("email = ? OR name = ?", req.Email, req.Name).First(&existingUser).Error; err == nil {
		return c.Status(409).JSON(fiber.Map{
			"error": "User already exists",
		})
	}

	//Generate password
	if req.GeneratePassword {
		password, err := utils.GenerateRandomPassword()
		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to generate password",
			})
		}
		req.Password = password
		// Send the email with the generated password
		go func(email, password string) {
			if err := utils.SendPasswordEmail(email, password); err != nil {
				log.Printf("Failed to send password email to %s: %v", email, err)
			}
		}(req.Email, req.Password)
	} else {
		if req.Password == "" || req.ConfirmPassword == "" {
			return c.Status(400).JSON(fiber.Map{
				"error": "Password required",
			})
		} else if req.Password != req.ConfirmPassword {
			return c.Status(400).JSON(fiber.Map{
				"error": "Passwords do not match",
			})
		}
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to hash password",
		})
	}

	// Check if manager exists
	if req.ManagerID != nil {
		var manager models.User
		if err := h.db.First(&manager, "id = ?", req.ManagerID).Error; err != nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "Manager not found",
			})
		}
	}

	// Check if department exists
	if req.DepartmentID != nil {
		var department models.Department
		if err := h.db.First(&department, "id = ?", req.DepartmentID).Error; err != nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "Department not found",
			})
		}
	}

	// Check if role exists
	if req.RoleIDs != nil {
		for _, roleID := range req.RoleIDs {
			var role models.Role
			if err := h.db.First(&role, "id = ?", roleID).Error; err != nil {
				return c.Status(404).JSON(fiber.Map{
					"error": "Role not found",
				})
			}
		}
	}

	//check for duplicate employee ID
	if req.EmployeeID != "" {
		if err := h.db.Where("employee_id = ?", req.EmployeeID).First(&models.User{}).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Employee ID already exists",
			})
		}
	}

	// Create user
	user := models.User{
		Name:         req.Name,
		Email:        req.Email,
		Password:     string(hashedPassword),
		Status:       "active",
		ManagerID:    req.ManagerID,
		RoleIDs:      req.RoleIDs,
		DepartmentID: req.DepartmentID,
	}

	if req.EmployeeID != "" {
		user.EmployeeID = &req.EmployeeID
	}

	if err := h.db.Create(&user).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create user",
		})
	}

	// Generate tokens
	token, refreshToken, expiresAt, err := h.generateTokens(user.ID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	// Create session
	session := models.UserSession{
		UserID:    user.ID,
		Token:     token,
		ExpiresAt: expiresAt,
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}

	if err := h.db.Create(&session).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create session",
		})
	}

	// Create audit log
	targetID, err := uuid.Parse(user.ID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}
	models.CreateAuditLog(h.db, &user.ID, "register", "user", &targetID,
		map[string]interface{}{"email": user.Email},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	// Remove password from response
	user.Password = ""

	return c.Status(201).JSON(AuthResponse{
		User:         &user,
		Token:        token,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	})
}

// Login authenticates a user
// POST /api/auth/login
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Find user
	var user models.User
	if err := h.db.Preload("Department").Where("email = ?", req.Email).First(&user).Error; err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid credentials",
		})
	}

	// Check if user is active
	if user.Status != "active" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Account is not active",
		})
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid credentials",
		})
	}

	// Generate tokens
	token, refreshToken, expiresAt, err := h.generateTokens(user.ID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	// Create session
	session := models.UserSession{
		UserID:    user.ID,
		Token:     token,
		ExpiresAt: expiresAt,
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}

	if err := h.db.Create(&session).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create session",
		})
	}

	// Create audit log
	targetID, err := uuid.Parse(user.ID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}
	models.CreateAuditLog(h.db, &user.ID, "login", "user", &targetID,
		map[string]interface{}{"ip": c.IP()},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	// Remove password from response
	user.Password = ""

	// Set HTTP-only cookies
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    token,
		Expires:  expiresAt,
		HTTPOnly: true,
		Secure:   true,  // Enable in production (requires HTTPS)
		SameSite: "lax", // or "strict" for better security
		Path:     "/",
	})

	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour), // 7 days
		HTTPOnly: true,
		Secure:   true,                // Enable in production (requires HTTPS)
		SameSite: "lax",               // or "strict" for better security
		Path:     "/api/auth/refresh", // Only send for refresh requests
	})

	// Return success response without tokens in the body
	return c.JSON(AuthResponse{
		User:         &user,
		Token:        token,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	})
}

// POST /api/auth/logout
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	// Get user ID and token from context (from auth middleware)
	userID, ok := c.Locals("userID").(string)
	if ok && userID != "" {
		// Parse userID to UUID for the database query
		userUUID, err := uuid.Parse(userID)
		if err == nil {
			// Invalidate session in database
			h.db.Model(&models.UserSession{}).
				Where("user_id = ?", userUUID).
				Update("is_active", false)

			// Create audit log
			targetID := userUUID  // Use the parsed UUID for the target ID
			auditUserID := userID // Use the string user ID for the audit user ID
			models.CreateAuditLog(h.db, &auditUserID, "logout", "user", &targetID,
				map[string]interface{}{},
				utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
		}
	}

	// Clear the access token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    "",
		Expires:  time.Now().Add(-1 * time.Hour), // Set to past date
		HTTPOnly: true,
		Path:     "/",
	})

	// Clear the refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Expires:  time.Now().Add(-1 * time.Hour), // Set to past date
		HTTPOnly: true,
		Path:     "/api/auth/refresh",
	})

	return c.JSON(fiber.Map{
		"message": "Logged out successfully",
	})
}

// Me returns current user information
// GET /api/auth/me
func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var user models.User
	if err := h.db.Preload("Department").Preload("Role").Preload("Manager").
		Where("id = ?", userID).First(&user).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	// Remove password
	user.Password = ""

	return c.JSON(user)
}

// RefreshToken generates new access token
// POST /api/auth/refresh
func (h *AuthHandler) RefreshToken(c *fiber.Ctx) error {
	// Get refresh token from cookie
	refreshToken := c.Cookies("refresh_token")
	if refreshToken == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "No refresh token provided",
		})
	}

	// Parse and validate refresh token
	token, err := jwt.Parse(refreshToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(config.AppConfig.JWTSecret), nil
	})

	if err != nil || !token.Valid {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid refresh token",
		})
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid token claims",
		})
	}

	userID, err := uuid.Parse(claims["user_id"].(string))
	if err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid user ID in token",
		})
	}

	// Convert UUID to string for token generation
	userIDStr := userID.String()

	// Generate new tokens
	newToken, newRefreshToken, expiresAt, err := h.generateTokens(userIDStr)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to generate tokens",
		})
	}

	// Set new tokens in HTTP-only cookies
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    newToken,
		Expires:  expiresAt,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "lax",
		Path:     "/",
	})

	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    newRefreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour), // 7 days
		HTTPOnly: true,
		Secure:   true,
		SameSite: "lax",
		Path:     "/api/auth/refresh",
	})

	return c.JSON(fiber.Map{
		"message":    "Token refreshed successfully",
		"expires_at": expiresAt,
	})
}

// generateTokens creates JWT access and refresh tokens
func (h *AuthHandler) generateTokens(userID string) (string, string, time.Time, error) {
	expiresAt := time.Now().Add(config.AppConfig.JWTExpiresIn)

	// Access token
	accessClaims := jwt.MapClaims{
		"user_id": userID, // userID is already a string
		"exp":     expiresAt.Unix(),
		"iat":     time.Now().Unix(),
		"type":    "access",
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	signedAccessToken, err := accessToken.SignedString([]byte(config.AppConfig.JWTSecret))
	if err != nil {
		return "", "", time.Time{}, err
	}

	// Refresh token (longer expiry)
	refreshExpiresAt := time.Now().Add(7 * 24 * time.Hour) // 7 days
	refreshClaims := jwt.MapClaims{
		"user_id": userID, // userID is already a string
		"exp":     refreshExpiresAt.Unix(),
		"iat":     time.Now().Unix(),
		"type":    "refresh",
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	signedRefreshToken, err := refreshToken.SignedString([]byte(config.AppConfig.JWTSecret))
	if err != nil {
		return "", "", time.Time{}, err
	}

	return signedAccessToken, signedRefreshToken, expiresAt, nil
}

// ChangePassword allows user to change their password
// POST /api/auth/change-password
func (h *AuthHandler) ChangePassword(c *fiber.Ctx) error {
	type ChangePasswordRequest struct {
		CurrentPassword string `json:"current_password" validate:"required"`
		NewPassword     string `json:"new_password" validate:"required,min=8"`
		ConfirmPassword string `json:"confirm_password" validate:"required"`
	}

	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var req ChangePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Check if passwords match
	if req.NewPassword != req.ConfirmPassword {
		return c.Status(400).JSON(fiber.Map{
			"error": "New password and confirm password do not match",
		})
	}

	// Get user
	var user models.User
	if err := h.db.Where("id = ?", userID).First(&user).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	// Verify current password
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword)); err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error": "Current password is incorrect",
		})
	}
	err := utils.ValidatePassword(req.NewPassword)
	if err != nil {
		//log.Println("ChangePasswordOthers: Error validating password: ", err.Error())
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": err.Error(),
		})
	}
	// Hash new password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to hash password",
		})
	}

	// Update password
	if err := h.db.Model(&user).Update("password", string(hashedPassword)).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update password",
		})
	}

	// Create audit log
	userIDPtr := &userID
	auditLog := models.AuditLog{
		UserID:    userIDPtr,
		Action:    "change_password",
		Resource:  "user",
		Details:   map[string]interface{}{},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		// Log the error but don't fail the request
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(fiber.Map{
		"message": "Password changed successfully",
	})
}

func (h *AuthHandler) ChangePasswordOthers(c *fiber.Ctx) error {
	payload := new(struct {
		UserID      string `json:"user_id"`
		NewPassword string `json:"new_password"`
	})

	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	if err := c.BodyParser(&payload); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	//check if user is admin
	var admin models.User
	if err := h.db.Where("id = ? AND name='admin' AND email='admin@example.com'", userID).Preload("Role").First(&admin).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "Not authorized to change password",
		})
	}

	//check if user exists
	var user models.User
	if err := h.db.Where("id = ?", payload.UserID).First(&user).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "User not found",
		})
	}

	err := utils.ValidatePassword(payload.NewPassword)
	if err != nil {
		//log.Println("ChangePasswordOthers: Error validating password: ", err.Error())
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": err.Error(),
		})
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(payload.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to hash password",
		})
	}

	// Update password
	if err := h.db.Model(&user).Update("password", string(hashedPassword)).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update password",
		})
	}

	// Create audit log
	userIDPtr := &user.ID
	auditLog := models.AuditLog{
		UserID:    userIDPtr,
		Action:    "change_password",
		Resource:  "user",
		Details:   map[string]interface{}{},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		// Log the error but don't fail the request
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Password changed successfully",
	})
}
