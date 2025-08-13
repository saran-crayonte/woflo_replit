package handlers

import (
	"database/sql"
	"strconv"
	"time"
	"woflo/database"
	"woflo/models"
	"woflo/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AdminHandler handles administrative operations
// Frontend usage: Used for system administration and monitoring
type AdminHandler struct {
	db *gorm.DB
}

func NewAdminHandler() *AdminHandler {
	return &AdminHandler{
		db: database.GetDB(),
	}
}

// GetSystemStats returns overall system statistics
// GET /api/admin/stats
func (h *AdminHandler) GetSystemStats(c *fiber.Ctx) error {
	var stats struct {
		// User stats
		TotalUsers    int64 `json:"total_users"`
		ActiveUsers   int64 `json:"active_users"`
		InactiveUsers int64 `json:"inactive_users"`

		// Workflow stats
		TotalWorkflows   int64 `json:"total_workflows"`
		ActiveWorkflows  int64 `json:"active_workflows"`
		TotalExecutions  int64 `json:"total_executions"`
		RecentExecutions int64 `json:"recent_executions_24h"`

		// Approval stats
		TotalApprovalRequests   int64 `json:"total_approval_requests"`
		PendingApprovalRequests int64 `json:"pending_approval_requests"`
		ApprovedRequests        int64 `json:"approved_requests"`
		RejectedRequests        int64 `json:"rejected_requests"`

		// Organization stats
		TotalDepartments int64 `json:"total_departments"`
		TotalRoles       int64 `json:"total_roles"`

		// Credential stats
		TotalCredentials  int64 `json:"total_credentials"`
		ActiveCredentials int64 `json:"active_credentials"`

		// System health
		DatabaseConnected bool      `json:"database_connected"`
		SystemUptime      time.Time `json:"system_uptime"`
	}

	// User statistics
	h.db.Model(&models.User{}).Count(&stats.TotalUsers)
	h.db.Model(&models.User{}).Where("status = 'active'").Count(&stats.ActiveUsers)
	h.db.Model(&models.User{}).Where("status != 'active'").Count(&stats.InactiveUsers)

	// Workflow statistics
	h.db.Model(&models.Workflow{}).Count(&stats.TotalWorkflows)
	h.db.Model(&models.Workflow{}).Where("is_active = true").Count(&stats.ActiveWorkflows)
	h.db.Model(&models.WorkflowExecution{}).Count(&stats.TotalExecutions)

	// Recent executions (last 24 hours)
	yesterday := time.Now().AddDate(0, 0, -1)
	h.db.Model(&models.WorkflowExecution{}).Where("started_at >= ?", yesterday).Count(&stats.RecentExecutions)

	// Approval statistics
	h.db.Model(&models.ApprovalRequest{}).Count(&stats.TotalApprovalRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'pending'").Count(&stats.PendingApprovalRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'approved'").Count(&stats.ApprovedRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'rejected'").Count(&stats.RejectedRequests)

	// Organization statistics
	h.db.Model(&models.Department{}).Count(&stats.TotalDepartments)
	h.db.Model(&models.Role{}).Count(&stats.TotalRoles)

	// Credential statistics
	h.db.Model(&models.Credential{}).Count(&stats.TotalCredentials)
	h.db.Model(&models.Credential{}).Where("is_active = true").Count(&stats.ActiveCredentials)

	// System health
	stats.DatabaseConnected = database.HealthCheck() == nil
	stats.SystemUptime = time.Now() // In real implementation, track actual uptime

	return c.JSON(stats)
}

// GetAllUsers returns all users with admin view
// GET /api/admin/users
func (h *AdminHandler) GetAllUsers(c *fiber.Ctx) error {
	// Parse query parameters
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	search := c.Query("search", "")
	status := c.Query("status", "")
	departmentID := c.Query("department_id", "")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	offset := (page - 1) * limit

	query := h.db.Model(&models.User{}).
		Preload("Department").
		//Preload("Roles").
		Preload("Manager")

	// Apply filters
	if search != "" {
		query = query.Where("name ILIKE ? OR email ILIKE ? OR employee_id ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if departmentID != "" {
		query = query.Where("department_id = ?", departmentID)
	}

	// Get total count
	var total int64
	query.Count(&total)

	// Get users
	var users []models.User
	if err := query.Offset(offset).Limit(limit).Order("created_at DESC").Find(&users).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch users",
		})
	}

	// Remove passwords from response
	for i := range users {
		users[i].Password = ""
	}

	return c.JSON(fiber.Map{
		"users": users,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// UpdateUserStatus updates a user's status (admin only)
// PUT /api/admin/users/:id/status
func (h *AdminHandler) UpdateUserStatus(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)
	targetUserID := c.Params("id")

	type UpdateStatusRequest struct {
		Status string `json:"status" validate:"required,oneof=active inactive pending"`
	}

	var req UpdateStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	var user models.User
	if err := h.db.Where("id = ?", targetUserID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	// Update user status
	if err := h.db.Model(&user).Update("status", req.Status).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update user status",
		})
	}

	// Create audit log
	auditUserID := userID                     // Create a new variable to avoid taking address of function parameter
	targetID, err := uuid.Parse(targetUserID) // Parse string to UUID
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid target user ID format",
		})
	}
	models.CreateAuditLog(h.db, &auditUserID, "update_status", "user", &targetID,
		map[string]interface{}{
			"old_status": user.Status,
			"new_status": req.Status,
		},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	// Remove password from response
	user.Password = ""

	return c.JSON(user)
}

// GetAuditLogs returns system audit logs
// GET /api/admin/audit-logs
func (h *AdminHandler) GetAuditLogs(c *fiber.Ctx) error {
	// Parse query parameters
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	action := c.Query("action", "")
	resource := c.Query("resource", "")
	userIDParam := c.Query("user_id", "")
	dateFrom := c.Query("date_from", "")
	dateTo := c.Query("date_to", "")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}

	offset := (page - 1) * limit

	query := h.db.Model(&models.AuditLog{}).
		Preload("User")

	// Apply filters
	if action != "" {
		query = query.Where("action = ?", action)
	}

	if resource != "" {
		query = query.Where("resource = ?", resource)
	}

	if userIDParam != "" {
		query = query.Where("user_id = ?", userIDParam)
	}

	if dateFrom != "" {
		if date, err := time.Parse("2006-01-02", dateFrom); err == nil {
			query = query.Where("created_at >= ?", date)
		}
	}

	if dateTo != "" {
		if date, err := time.Parse("2006-01-02", dateTo); err == nil {
			query = query.Where("created_at <= ?", date.AddDate(0, 0, 1))
		}
	}

	// Get total count
	var total int64
	query.Count(&total)

	// Get audit logs
	var auditLogs []models.AuditLog
	if err := query.Offset(offset).Limit(limit).Order("created_at DESC").Find(&auditLogs).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch audit logs",
		})
	}

	return c.JSON(fiber.Map{
		"audit_logs": auditLogs,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// GetSystemHealth returns detailed system health information
// GET /api/admin/health
func (h *AdminHandler) GetSystemHealth(c *fiber.Ctx) error {
	health := map[string]interface{}{
		"timestamp": time.Now(),
		"status":    "healthy",
		"services":  map[string]interface{}{},
	}

	// Check database health
	if err := database.HealthCheck(); err != nil {
		health["services"].(map[string]interface{})["database"] = map[string]interface{}{
			"status": "unhealthy",
			"error":  err.Error(),
		}
		health["status"] = "unhealthy"
	} else {
		health["services"].(map[string]interface{})["database"] = map[string]interface{}{
			"status": "healthy",
		}
	}

	// Check recent execution performance
	var recentFailures int64
	oneHourAgo := time.Now().Add(-1 * time.Hour)
	h.db.Model(&models.WorkflowExecution{}).
		Where("started_at >= ? AND status = 'failed'", oneHourAgo).
		Count(&recentFailures)

	health["services"].(map[string]interface{})["workflow_execution"] = map[string]interface{}{
		"status":          "healthy",
		"recent_failures": recentFailures,
	}

	if recentFailures > 10 { // Threshold for concern
		health["services"].(map[string]interface{})["workflow_execution"].(map[string]interface{})["status"] = "degraded"
		if health["status"] == "healthy" {
			health["status"] = "degraded"
		}
	}

	return c.JSON(health)
}

// GetActiveUsers returns currently active users and sessions
// GET /api/admin/active-users
func (h *AdminHandler) GetActiveUsers(c *fiber.Ctx) error {
	// Get active sessions from last 24 hours
	yesterday := time.Now().AddDate(0, 0, -1)

	var activeSessions []models.UserSession
	if err := h.db.Preload("User").
		Where("is_active = true AND created_at >= ?", yesterday).
		Order("created_at DESC").
		Find(&activeSessions).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch active sessions",
		})
	}

	// Group by user and get latest session info
	userSessions := make(map[string]models.UserSession)
	for _, session := range activeSessions {
		if existing, exists := userSessions[session.UserID]; !exists || session.CreatedAt.After(existing.CreatedAt) {
			userSessions[session.UserID] = session
		}
	}

	// Convert to slice
	var activeUsers []map[string]interface{}
	for _, session := range userSessions {
		if session.User != nil {
			session.User.Password = "" // Remove password
			activeUsers = append(activeUsers, map[string]interface{}{
				"user":        session.User,
				"last_active": session.CreatedAt,
				"ip_address":  session.IPAddress,
				"user_agent":  session.UserAgent,
			})
		}
	}

	return c.JSON(fiber.Map{
		"active_users": activeUsers,
		"count":        len(activeUsers),
	})
}

// GetExecutionMetrics returns execution performance metrics
// GET /api/admin/execution-metrics
func (h *AdminHandler) GetExecutionMetrics(c *fiber.Ctx) error {
	timeRange := c.Query("time_range", "7d")

	var timeFilter time.Time
	switch timeRange {
	case "1d":
		timeFilter = time.Now().AddDate(0, 0, -1)
	case "7d":
		timeFilter = time.Now().AddDate(0, 0, -7)
	case "30d":
		timeFilter = time.Now().AddDate(0, 0, -30)
	default:
		timeFilter = time.Now().AddDate(0, 0, -7)
	}

	// Get execution statistics
	var metrics struct {
		TotalExecutions      int64   `json:"total_executions"`
		SuccessfulExecutions int64   `json:"successful_executions"`
		FailedExecutions     int64   `json:"failed_executions"`
		AverageDuration      float64 `json:"average_duration_ms"`
		MedianDuration       float64 `json:"median_duration_ms"`
		MinDuration          int64   `json:"min_duration_ms"`
		MaxDuration          int64   `json:"max_duration_ms"`
	}

	query := h.db.Model(&models.WorkflowExecution{}).
		Where("started_at >= ?", timeFilter)

	query.Count(&metrics.TotalExecutions)
	query.Where("status = 'success'").Count(&metrics.SuccessfulExecutions)
	query.Where("status = 'failed'").Count(&metrics.FailedExecutions)

	// Duration statistics
	var avgDuration, minDuration, maxDuration sql.NullFloat64
	query.Where("status = 'success' AND duration IS NOT NULL").
		Select("AVG(duration), MIN(duration), MAX(duration)").
		Row().Scan(&avgDuration, &minDuration, &maxDuration)

	if avgDuration.Valid {
		metrics.AverageDuration = avgDuration.Float64
	}
	if minDuration.Valid {
		metrics.MinDuration = int64(minDuration.Float64)
	}
	if maxDuration.Valid {
		metrics.MaxDuration = int64(maxDuration.Float64)
	}

	// Get daily breakdown
	var dailyStats []map[string]interface{}
	rows, err := h.db.Raw(`
		SELECT 
			DATE(started_at) as date,
			COUNT(*) as total,
			COUNT(CASE WHEN status = 'success' THEN 1 END) as successful,
			COUNT(CASE WHEN status = 'failed' THEN 1 END) as failed,
			AVG(CASE WHEN status = 'success' THEN duration END) as avg_duration
		FROM workflow_executions 
		WHERE started_at >= ? 
		GROUP BY DATE(started_at) 
		ORDER BY date
	`, timeFilter).Rows()

	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var date time.Time
			var total, successful, failed int64
			var avgDur sql.NullFloat64

			if err := rows.Scan(&date, &total, &successful, &failed, &avgDur); err == nil {
				stat := map[string]interface{}{
					"date":       date.Format("2006-01-02"),
					"total":      total,
					"successful": successful,
					"failed":     failed,
				}
				if avgDur.Valid {
					stat["average_duration"] = avgDur.Float64
				}
				dailyStats = append(dailyStats, stat)
			}
		}
	}

	return c.JSON(fiber.Map{
		"metrics":     metrics,
		"daily_stats": dailyStats,
		"time_range":  timeRange,
	})
}

// CleanupOldData removes old audit logs and expired sessions
// POST /api/admin/cleanup
func (h *AdminHandler) CleanupOldData(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)

	type CleanupRequest struct {
		AuditLogDays int `json:"audit_log_days" validate:"min=1,max=365"`
		SessionDays  int `json:"session_days" validate:"min=1,max=90"`
	}

	var req CleanupRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	var results struct {
		AuditLogsDeleted int64 `json:"audit_logs_deleted"`
		SessionsDeleted  int64 `json:"sessions_deleted"`
	}

	// Clean old audit logs
	auditCutoff := time.Now().AddDate(0, 0, -req.AuditLogDays)
	if err := h.db.Where("created_at < ?", auditCutoff).Delete(&models.AuditLog{}).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to cleanup audit logs",
		})
	}

	// Clean expired sessions
	sessionCutoff := time.Now().AddDate(0, 0, -req.SessionDays)
	result := h.db.Where("expires_at < ? OR (is_active = false AND created_at < ?)",
		time.Now(), sessionCutoff).Delete(&models.UserSession{})
	if result.Error != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to cleanup sessions",
		})
	}
	results.SessionsDeleted = result.RowsAffected

	// Create audit log for cleanup action
	auditUserID := userID // Create a new variable to avoid taking address of function parameter
	models.CreateAuditLog(h.db, &auditUserID, "cleanup", "system", nil,
		map[string]interface{}{
			"audit_log_days": req.AuditLogDays,
			"session_days":   req.SessionDays,
			"results":        results,
		},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(fiber.Map{
		"message": "Cleanup completed successfully",
		"results": results,
	})
}
