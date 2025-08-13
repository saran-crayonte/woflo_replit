package handlers

import (
	"database/sql"
	"fmt"
	"log"
	"path/filepath"
	"time"
	"woflo/database"
	"woflo/models"
	"woflo/utils"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// OrganizationHandler handles organizational structure operations
// Frontend usage: Used in OrganizationalStructure component for managing departments, roles, and users
type OrganizationHandler struct {
	db *gorm.DB
}

func NewOrganizationHandler() *OrganizationHandler {
	return &OrganizationHandler{
		db: database.GetDB(),
	}
}

// Department endpoints

// CreateDepartmentRequest represents department creation data
type CreateDepartmentRequest struct {
	Name        string         `json:"name" validate:"required,min=2,max=100"`
	Description string         `json:"description,omitempty"`
	ParentID    *uuid.UUID     `json:"parent_id,omitempty"`
	ManagersID  pq.StringArray `json:"managers_id,omitempty"`
	Level       int            `json:"level" validate:"required,min=1"`
}

// UpdateDepartmentRequest represents department update data
type UpdateDepartmentRequest struct {
	Name        string         `json:"name,omitempty" validate:"omitempty,min=2,max=100"`
	Description string         `json:"description,omitempty"`
	ManagersID  pq.StringArray `json:"managers_id,omitempty"`
}
type DepartmentResponse struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Description  string               `json:"description"`
	ParentID     *string              `json:"parent_id"`
	ManagersID   pq.StringArray       `json:"managers_id"`
	ManagersName []string             `json:"managers_name"`
	Level        int                  `json:"level"`
	Users        []models.User        `json:"users,omitempty"`
	Roles        []models.Role        `json:"roles,omitempty"`
	Children     []DepartmentResponse `json:"children,omitempty"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
	UserCount    int                  `json:"user_count"`
}

// GetDepartments returns list of departments with hierarchy
// GET /api/organization/departments
func (h *OrganizationHandler) GetDepartments(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	query := h.db.Model(&models.Department{}).
		Preload("Children", func(db *gorm.DB) *gorm.DB { return db.Order("level, name") }) // Enable GORM to preload children

	var departments []models.Department
	if err := query.Order("level, name").Find(&departments).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch departments",
		})
	}

	// Fetch user counts
	var deptUserCounts []struct {
		DepartmentID string
		Count        int64
	}
	if err := h.db.Model(&models.User{}).
		Select("department_id, COUNT(*) as count").
		Where("department_id IS NOT NULL").
		Group("department_id").
		Scan(&deptUserCounts).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user counts",
		})
	}

	// Map department ID to count
	userCountMap := make(map[string]int64)
	for _, d := range deptUserCounts {
		userCountMap[d.DepartmentID] = d.Count
	}

	// Attach counts directly
	for i := range departments {
		departments[i].UserCount = int(userCountMap[departments[i].ID])
	}

	// Build hierarchical structure
	deptMap := make(map[string]*models.Department)
	var rootDepartments []*models.Department

	for i := range departments {
		dept := &departments[i]
		dept.Children = []*models.Department{} // initialize
		deptMap[dept.ID] = dept
	}

	for _, dept := range departments {
		if dept.ParentID != nil {
			if parent, exists := deptMap[*dept.ParentID]; exists {
				parent.Children = append(parent.Children, deptMap[dept.ID])
			}
		} else {
			rootDepartments = append(rootDepartments, deptMap[dept.ID])
		}
	}

	// Fetch manager names in bulk and map manager_id -> name
	managerIDs := make([]string, 0)
	managerIDSet := make(map[string]struct{})
	for _, dept := range departments {
		if dept.ManagersID != nil {
			for _, id := range dept.ManagersID {
				if _, exists := managerIDSet[id]; !exists {
					managerIDSet[id] = struct{}{}
					managerIDs = append(managerIDs, id)
				}
			}
		}
	}

	managerNameMap := make(map[string]string)
	if len(managerIDs) > 0 {
		var managers []models.User
		if err := h.db.Model(&models.User{}).
			Select("id, name").
			Where("id IN ?", managerIDs).
			Find(&managers).Error; err == nil {
			for _, m := range managers {
				managerNameMap[m.ID] = m.Name
			}
		}
	}

	// Helper to convert *models.Department tree to DepartmentResponse tree
	var convert func(*models.Department) DepartmentResponse
	convert = func(d *models.Department) DepartmentResponse {
		var managerNames []string
		if len(d.ManagersID) > 0 {
			for _, id := range d.ManagersID {
				if name, ok := managerNameMap[id]; ok {
					managerNames = append(managerNames, name)
				}
			}
		}

		resp := DepartmentResponse{
			ID:           d.ID,
			Name:         d.Name,
			Description:  d.Description,
			ParentID:     d.ParentID,
			ManagersID:   d.ManagersID,
			ManagersName: managerNames,
			Level:        d.Level,
			Users:        d.Users,
			Roles:        d.Roles,
			CreatedAt:    d.CreatedAt,
			UpdatedAt:    d.UpdatedAt,
			UserCount:    d.UserCount,
			Children:     make([]DepartmentResponse, 0),
		}
		for _, child := range d.Children {
			resp.Children = append(resp.Children, convert(child))
		}
		return resp
	}

	rootResponses := make([]DepartmentResponse, 0, len(rootDepartments))
	for _, rd := range rootDepartments {
		rootResponses = append(rootResponses, convert(rd))
	}

	return c.JSON(rootResponses)
}

func (h *OrganizationHandler) GetDepartment(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	departmentID := c.Params("id")

	var department models.Department
	query := h.db.Model(&models.Department{}).Preload("Children", func(db *gorm.DB) *gorm.DB { return db.Order("level, name") }).Where("id = ?", departmentID)

	if err := query.First(&department).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch department",
		})
	}

	// Fetch user count for this department
	var userCount int64
	if err := h.db.Model(&models.User{}).Where("department_id = ?", department.ID).Count(&userCount).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user count",
		})
	}
	department.UserCount = int(userCount)

	// Collect manager IDs from department tree
	managerIDs := make([]string, 0)
	managerIDSet := make(map[string]struct{})
	var gather func(*models.Department)
	gather = func(dep *models.Department) {
		if dep.ManagersID != nil {
			for _, id := range dep.ManagersID {
				if _, ok := managerIDSet[id]; !ok {
					managerIDSet[id] = struct{}{}
					managerIDs = append(managerIDs, id)
				}
			}
		}
		for _, child := range dep.Children {
			gather(child)
		}
	}
	gather(&department)

	managerNameMap := make(map[string]string)
	if len(managerIDs) > 0 {
		var managers []models.User
		if err := h.db.Model(&models.User{}).
			Select("id, name").
			Where("id IN ?", managerIDs).
			Find(&managers).Error; err == nil {
			for _, m := range managers {
				managerNameMap[m.ID] = m.Name
			}
		}
	}

	// Convert department tree to DepartmentResponse
	var convert func(*models.Department) DepartmentResponse
	convert = func(d *models.Department) DepartmentResponse {
		var managerNames []string
		if len(d.ManagersID) > 0 {
			for _, id := range d.ManagersID {
				if name, ok := managerNameMap[id]; ok {
					managerNames = append(managerNames, name)
				}
			}
		}

		resp := DepartmentResponse{
			ID:           d.ID,
			Name:         d.Name,
			Description:  d.Description,
			ParentID:     d.ParentID,
			ManagersID:   d.ManagersID,
			ManagersName: managerNames,
			Level:        d.Level,
			Users:        d.Users,
			Roles:        d.Roles,
			CreatedAt:    d.CreatedAt,
			UpdatedAt:    d.UpdatedAt,
			UserCount:    d.UserCount,
			Children:     make([]DepartmentResponse, 0),
		}
		for _, child := range d.Children {
			resp.Children = append(resp.Children, convert(child))
		}
		return resp
	}

	return c.JSON(convert(&department))
}

func (h *OrganizationHandler) GetDepartmentManagers(c *fiber.Ctx) error {
	// Define a struct to hold the department-manager relationship
	type DepartmentManager struct {
		DepartmentID   string `json:"department_id"`
		DepartmentName string `json:"department_name"`
		ManagerID      string `json:"manager_id"`
	}

	// Get all department-manager relationships
	var deptManagers []DepartmentManager

	// First, get all departments with their managers
	var departments []models.Department
	if err := h.db.Find(&departments).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch departments",
		})
	}

	// Process departments to extract manager relationships
	var managerIDs []string
	deptManagerMap := make(map[string][]string) // managerID -> []departmentNames

	for _, dept := range departments {
		for _, managerID := range dept.ManagersID {
			if managerID == "" {
				continue
			}
			// Add to manager IDs if not already present
			found := false
			for _, id := range managerIDs {
				if id == managerID {
					found = true
					break
				}
			}
			if !found {
				managerIDs = append(managerIDs, managerID)
			}

			// Add to department-manager relationship
			deptManagers = append(deptManagers, DepartmentManager{
				DepartmentID:   dept.ID,
				DepartmentName: dept.Name,
				ManagerID:      managerID,
			})

			// Build map for manager to departments
			deptManagerMap[managerID] = append(deptManagerMap[managerID], dept.Name)
		}
	}

	if len(managerIDs) == 0 {
		return c.JSON([]interface{}{})
	}

	// Get manager details
	var managers []models.User
	if err := h.db.Where("id IN (?)", managerIDs).
		Select("id", "name", "email", "employee_id").
		Find(&managers).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch manager details",
		})
	}

	// Prepare response with department information
	type ManagerResponse struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Email        string   `json:"email"`
		EmployeeID   *string  `json:"employee_id,omitempty"`
		DepartmentID string   `json:"department_id,omitempty"`
		Department   string   `json:"department,omitempty"`
		Departments  []string `json:"departments,omitempty"` // All departments this manager manages
	}

	// Create a map of manager ID to manager response for easy lookup
	managerResponses := make(map[string]*ManagerResponse)
	var response []*ManagerResponse

	// First pass: create manager entries
	for _, manager := range managers {
		depts := deptManagerMap[manager.ID]
		managerResp := &ManagerResponse{
			ID:          manager.ID,
			Name:        manager.Name,
			Email:       manager.Email,
			EmployeeID:  manager.EmployeeID,
			Departments: depts,
		}
		managerResponses[manager.ID] = managerResp
		response = append(response, managerResp)
	}

	return c.JSON(response)
}

// CreateDepartment creates a new department
// POST /api/organization/departments
func (h *OrganizationHandler) CreateDepartment(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var req CreateDepartmentRequest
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
	// Validate parent department exists if specified
	if req.ParentID != nil {
		var parentDept models.Department
		if err := h.db.Where("id = ?", *req.ParentID).First(&parentDept).Error; err != nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "Parent department not found",
			})
		}
		// Auto-calculate level based on parent
		req.Level = parentDept.Level + 1
	}
	var existingType models.Department
	if err := h.db.Where("name = ?", req.Name).First(&existingType).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Department already exists",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing department",
		})
	}

	// Validate manager exists if specified
	if req.ManagersID != nil {
		for _, managerID := range req.ManagersID {
			var manager models.User
			if err := h.db.Where("id = ? AND status = 'active'", managerID).First(&manager).Error; err != nil {
				return c.Status(404).JSON(fiber.Map{
					"error": "Manager not found or inactive",
				})
			}

			//count the number of users with that manager id
			var count int64
			if err := h.db.Model(&models.User{}).Where("manager_id = ?", managerID).Count(&count).Error; err != nil {
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to verify manager assignments",
				})
			}

			if count == 0 {
				return c.Status(404).JSON(fiber.Map{
					"error": "Manager must have at least one direct report",
				})
			}
		}
	}

	// Convert UUID pointers to string pointers
	var parentIDStr *string

	if req.ParentID != nil {
		parentID := req.ParentID.String()
		parentIDStr = &parentID
	}

	department := models.Department{
		Name:        req.Name,
		Description: req.Description,
		ParentID:    parentIDStr,
		ManagersID:  req.ManagersID,
		Level:       req.Level,
	}

	if err := h.db.Create(&department).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create department",
		})
	}

	// Load relationships
	h.db.Preload("Parent").First(&department, department.ID)

	// Create audit log
	deptID := department.ID
	deptUUID, _ := uuid.Parse(deptID) // Parse string ID to UUID
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     "create",
		Resource:   "department",
		ResourceID: &deptUUID,
		Details:    map[string]interface{}{"name": department.Name, "level": department.Level},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		// Log the error but don't fail the request
		log.Printf("Failed to create audit log: %v", err)
	}

	// Build manager name
	var managerNames []string
	if len(department.ManagersID) > 0 {
		// Convert pq.StringArray to []interface{} for the IN clause
		managerIDs := make([]interface{}, len(department.ManagersID))
		for i, id := range department.ManagersID {
			managerIDs[i] = id
		}

		// Fetch all manager names in a single query
		var managers []struct {
			ID   string
			Name string
		}

		if err := h.db.Table("users").
			Select("id, name").
			Where("id IN (?)", managerIDs).
			Find(&managers).Error; err != nil {
			log.Printf("Failed to fetch manager names: %v", err)
			// Continue with empty manager names instead of failing
		} else {
			managerNames = make([]string, 0, len(managers))
			for _, m := range managers {
				if m.Name != "" { // Only add non-empty names
					managerNames = append(managerNames, m.Name)
				}
			}
		}
	}

	resp := DepartmentResponse{
		ID:           department.ID,
		Name:         department.Name,
		Description:  department.Description,
		ParentID:     department.ParentID,
		ManagersID:   department.ManagersID,
		ManagersName: managerNames,
		Level:        department.Level,
		Users:        department.Users,
		Roles:        department.Roles,
		CreatedAt:    department.CreatedAt,
		UpdatedAt:    department.UpdatedAt,
		UserCount:    department.UserCount,
		Children:     []DepartmentResponse{},
	}

	return c.Status(201).JSON(resp)
}

// UpdateDepartment updates an existing department
// PUT /api/organization/departments/:id
func (h *OrganizationHandler) UpdateDepartment(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	departmentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid department ID",
		})
	}

	var req UpdateDepartmentRequest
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

	var department models.Department
	if err := h.db.Where("id = ?", departmentID).First(&department).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Department not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch department",
		})
	}

	// Check if name is being updated and if the new name already exists
	if req.Name != "" && req.Name != department.Name {
		var existingDepartment models.Department
		if err := h.db.Where("name = ?", req.Name).First(&existingDepartment).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Department already exists",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing workflow",
			})
		}
	}

	// Validate manager exists if specified
	if req.ManagersID != nil {
		for _, managerID := range req.ManagersID {
			var manager models.User
			if err := h.db.Where("id = ? AND status = 'active'", managerID).First(&manager).Error; err != nil {
				return c.Status(404).JSON(fiber.Map{
					"error": "Manager not found or inactive",
				})
			}
		}
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.ManagersID != nil {
		updates["managers_id"] = req.ManagersID
	}

	if err := h.db.Model(&department).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update department",
		})
	}

	// Load updated department
	h.db.Preload("Parent").First(&department, departmentID)

	// Create audit log
	deptUUID := departmentID // departmentID is already a uuid.UUID
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     "update",
		Resource:   "department",
		ResourceID: &deptUUID,
		Details:    map[string]interface{}{"updates": updates},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		// Log the error but don't fail the request
		log.Printf("Failed to create audit log: %v", err)
	}

	// Build manager name ptr
	var managerNames []string
	if len(department.ManagersID) > 0 {
		// Convert pq.StringArray to []interface{} for the IN clause
		managerIDs := make([]interface{}, len(department.ManagersID))
		for i, id := range department.ManagersID {
			managerIDs[i] = id
		}

		// Fetch all manager names in a single query
		var managers []struct {
			ID   string
			Name string
		}

		if err := h.db.Table("users").
			Select("id, name").
			Where("id IN (?)", managerIDs).
			Find(&managers).Error; err != nil {
			log.Printf("Failed to fetch managers: %v", err)
			// Continue with empty manager names instead of failing
		} else {
			managerNames = make([]string, 0, len(managers))
			for _, m := range managers {
				if m.Name != "" { // Only add non-empty names
					managerNames = append(managerNames, m.Name)
				}
			}
		}
	}

	respUpd := DepartmentResponse{
		ID:           department.ID,
		Name:         department.Name,
		Description:  department.Description,
		ParentID:     department.ParentID,
		ManagersID:   department.ManagersID,
		ManagersName: managerNames,
		Level:        department.Level,
		Users:        department.Users,
		Roles:        department.Roles,
		CreatedAt:    department.CreatedAt,
		UpdatedAt:    department.UpdatedAt,
		UserCount:    department.UserCount,
		Children:     []DepartmentResponse{},
	}

	return c.JSON(respUpd)
}

// DeleteDepartment deletes a department
// DELETE /api/organization/departments/:id
func (h *OrganizationHandler) DeleteDepartment(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	departmentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid department ID",
		})
	}

	var department models.Department
	if err := h.db.Where("id = ?", departmentID).First(&department).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Department not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch department",
		})
	}

	// Check if department has children
	var childCount int64
	h.db.Model(&models.Department{}).Where("parent_id = ?", departmentID).Count(&childCount)
	if childCount > 0 {
		return c.Status(400).JSON(fiber.Map{
			"error": "Cannot delete department with child departments",
		})
	}

	// Check if department has users
	var userCount int64
	h.db.Model(&models.User{}).Where("department_id = ?", departmentID).Count(&userCount)
	if userCount > 0 {
		return c.Status(400).JSON(fiber.Map{
			"error": "Cannot delete department with assigned users",
		})
	}

	if err := h.db.Delete(&department).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete department",
		})
	}

	// Create audit log
	deptUUID := departmentID // departmentID is already a uuid.UUID
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     "delete",
		Resource:   "department",
		ResourceID: &deptUUID,
		Details:    map[string]interface{}{"name": department.Name},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		// Log the error but don't fail the request
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(fiber.Map{
		"message": "Department deleted successfully",
	})
}

// Role endpoints

// CreateRoleRequest represents role creation data
type CreateRoleRequest struct {
	Name           string                     `json:"name" validate:"required,min=2,max=100"`
	Description    string                     `json:"description,omitempty"`
	DepartmentID   *uuid.UUID                 `json:"department_id,omitempty"`
	Level          int                        `json:"level" validate:"required,min=1"`
	Permissions    pq.StringArray             `json:"permissions,omitempty"`
	CanApprove     bool                       `json:"can_approve"`
	ApprovalLimits *models.ApprovalLimitsJSON `json:"approval_limits,omitempty"`
}

// UpdateRoleRequest represents role update data
type UpdateRoleRequest struct {
	Name           string                     `json:"name,omitempty" validate:"omitempty,min=2,max=100"`
	Description    string                     `json:"description,omitempty"`
	DepartmentID   *uuid.UUID                 `json:"department_id,omitempty"`
	Level          *int                       `json:"level,omitempty" validate:"omitempty,min=1"`
	Permissions    pq.StringArray             `json:"permissions,omitempty"`
	CanApprove     *bool                      `json:"can_approve,omitempty"`
	ApprovalLimits *models.ApprovalLimitsJSON `json:"approval_limits,omitempty"`
}

// GetRoles returns list of roles
// GET /api/organization/roles
func (h *OrganizationHandler) GetRoles(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)
	if userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// First, get all roles
	var roles []models.Role
	if err := h.db.Preload("Department").
		Order("level, name").
		Find(&roles).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch roles",
		})
	}

	if len(roles) == 0 {
		return c.JSON([]models.Role{})
	}

	// Get all role IDs
	roleIDs := make([]string, 0, len(roles))
	roleMap := make(map[string]*models.Role, len(roles))
	for i := range roles {
		roleIDs = append(roleIDs, roles[i].ID)
		roleMap[roles[i].ID] = &roles[i]
	}

	// Get user counts for each role
	var roleUserCounts []struct {
		RoleID string
		Count  int64
	}

	// Using unnest to work with the text array directly
	if err := h.db.Raw(`
    SELECT role_id, COUNT(DISTINCT user_id) as count
    FROM (
        SELECT u.id as user_id, unnest(u.role_ids) as role_id
        FROM users u
        WHERE u.role_ids IS NOT NULL AND array_length(u.role_ids, 1) > 0
    ) user_roles
    WHERE role_id = ANY(?)
    GROUP BY role_id
`, pq.Array(roleIDs)).Scan(&roleUserCounts).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user counts: " + err.Error(),
		})
	}

	// Map counts to roles
	for _, ruc := range roleUserCounts {
		if role, exists := roleMap[ruc.RoleID]; exists {
			role.UserCount = int(ruc.Count)
		}
	}

	return c.JSON(roles)
}
func (h *OrganizationHandler) GetRoleByApprove(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)
	if userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	query := h.db.Model(&models.Role{}).
		Preload("Department")

	var roles []models.Role
	if err := query.Order("level, name").Find(&roles).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch roles",
		})
	}

	// Fetch user counts by role ID
	var roleUserCounts []struct {
		RoleID string
		Count  int64
	}
	if err := h.db.Model(&models.User{}).
		Select("role_ids, COUNT(*) as count").
		Where("role_ids IS NOT NULL AND can_approve = ?", true). // Filter by can_approve").
		Group("role_ids").
		Scan(&roleUserCounts).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user counts",
		})
	}

	// Map role ID to user count
	countMap := make(map[string]int64)
	for _, r := range roleUserCounts {
		countMap[r.RoleID] = r.Count
	}

	// Attach user count directly to each role
	for i := range roles {
		roles[i].UserCount = int(countMap[roles[i].ID])
	}

	return c.JSON(roles)
}

//func (h *OrganizationHandler) GetRoles(c *fiber.Ctx) error {
//	userID := c.Locals("userID").(string)
//	fmt.Println(userID)
//
//	departmentID := c.Query("department_id", "")
//	canApprove := c.Query("can_approve", "")
//
//	query := h.db.Model(&models.Role{}).
//		Preload("Department")
//
//	if departmentID != "" {
//		query = query.Where("department_id = ?", departmentID)
//	}
//
//	if canApprove != "" {
//		if canApprove == "true" {
//			query = query.Where("can_approve = ?", true)
//		} else if canApprove == "false" {
//			query = query.Where("can_approve = ?", false)
//		}
//	}
//
//	var roles []models.Role
//	if err := query.Order("level, name").Find(&roles).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch roles",
//		})
//	}
//
//	// Fetch user counts by role ID
//	var roleUserCounts []struct {
//		RoleID string
//		Count  int64
//	}
//	if err := h.db.Model(&models.User{}).
//		Select("role_id, COUNT(*) as count").
//		Where("role_id IS NOT NULL").
//		Group("role_id").
//		Scan(&roleUserCounts).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch user counts",
//		})
//	}
//
//	// Map role ID to user count
//	countMap := make(map[string]int64)
//	for _, r := range roleUserCounts {
//		countMap[r.RoleID] = r.Count
//	}
//
//	// Build the final response
//	type RoleResponse struct {
//		models.Role
//		UserCount int64 `json:"user_count"`
//	}
//
//	var roleResponses []RoleResponse
//	for _, role := range roles {
//		roleResponses = append(roleResponses, RoleResponse{
//			Role:      role,
//			UserCount: countMap[role.ID],
//		})
//	}
//
//	return c.JSON(fiber.Map{
//		"roles": roleResponses,
//	})
//}

func (h *OrganizationHandler) GetRole(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)
	if userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	roleID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid role ID",
		})
	}

	var role models.Role
	if err := h.db.Preload("Department").Where("id = ?", roleID).First(&role).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "Role not found",
		})
	}

	// Fetch user counts by role ID
	var userCount int64
	if err := h.db.Model(&models.User{}).
		Where("role_ids @> ?", pq.StringArray{roleID.String()}).
		Count(&userCount).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user counts",
		})
	}
	role.UserCount = int(userCount)
	return c.JSON(role)
}

// CreateRole creates a new role
// POST /api/organization/roles
func (h *OrganizationHandler) CreateRole(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	var req CreateRoleRequest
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
	// Check if the role with the same name already exists
	var existingRole models.Role
	if err := h.db.Where("name = ?", req.Name).First(&existingRole).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Role already exists",
		})
	}
	// Validate department exists if specified
	if req.DepartmentID != nil {
		var department models.Department
		if err := h.db.Where("id = ?", *req.DepartmentID).First(&department).Error; err != nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "Department not found",
			})
		}
	}

	// Convert DepartmentID from *uuid.UUID to *string if needed
	var deptID *string
	if req.DepartmentID != nil {
		deptIDStr := req.DepartmentID.String()
		deptID = &deptIDStr
	}

	role := models.Role{
		Name:           req.Name,
		Description:    req.Description,
		DepartmentID:   deptID,
		Level:          req.Level,
		Permissions:    req.Permissions,
		CanApprove:     req.CanApprove,
		ApprovalLimits: req.ApprovalLimits,
	}

	if err := h.db.Create(&role).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create role",
		})
	}

	// Load relationships
	h.db.Preload("Department").First(&role, role.ID)

	// Create audit log
	userIDStr := userID
	roleID, _ := uuid.Parse(role.ID) // Parse string ID to UUID
	auditLog := models.AuditLog{
		UserID:     &userIDStr,
		Action:     "create",
		Resource:   "role",
		ResourceID: &roleID,
		Details:    map[string]interface{}{"name": role.Name, "can_approve": role.CanApprove},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.Status(201).JSON(role)
}

// UpdateRole updates an existing role
// PUT /api/organization/roles/:id
func (h *OrganizationHandler) UpdateRole(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	roleID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid role ID",
		})
	}

	var req UpdateRoleRequest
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

	var role models.Role
	if err := h.db.Where("id = ?", roleID).First(&role).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Role not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch role",
		})
	}
	if req.Name != "" && req.Name != role.Name {
		var existingRole models.Role
		if err := h.db.Where("name = ?", req.Name).First(&existingRole).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "role already exists",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing role",
			})
		}
	}
	// Validate department exists if specified
	if req.DepartmentID != nil {
		var department models.Department
		if err := h.db.Where("id = ?", *req.DepartmentID).First(&department).Error; err != nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "Department not found",
			})
		}
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.DepartmentID != nil {
		updates["department_id"] = *req.DepartmentID
	}
	if req.Level != nil {
		updates["level"] = *req.Level
	}
	if req.Permissions != nil {
		updates["permissions"] = req.Permissions
	}
	if req.CanApprove != nil {
		updates["can_approve"] = *req.CanApprove
	}
	if req.ApprovalLimits != nil {
		updates["approval_limits"] = req.ApprovalLimits
	}

	if err := h.db.Model(&role).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update role",
		})
	}

	// Load updated role
	h.db.Preload("Department").First(&role, roleID)

	// Create audit log
	userIDStr := userID
	auditLog := models.AuditLog{
		UserID:     &userIDStr,
		Action:     "update",
		Resource:   "role",
		ResourceID: &roleID, // roleID is already a uuid.UUID
		Details:    map[string]interface{}{"updates": updates},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(role)
}

// DeleteRole deletes a role
// DELETE /api/organization/roles/:id
func (h *OrganizationHandler) DeleteRole(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)

	roleID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid role ID",
		})
	}

	var role models.Role
	if err := h.db.Where("id = ?", roleID).First(&role).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Role not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch role",
		})
	}

	// Check if role has users
	var userCount int64
	h.db.Model(&models.User{}).Where("role_ids @> ?", pq.StringArray{roleID.String()}).Count(&userCount)
	if userCount > 0 {
		return c.Status(400).JSON(fiber.Map{
			"error": "Cannot delete role with assigned users",
		})
	}

	if err := h.db.Delete(&role).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete role",
		})
	}

	// Create audit log
	userIDStr := userID
	auditLog := models.AuditLog{
		UserID:     &userIDStr,
		Action:     "delete",
		Resource:   "role",
		ResourceID: &roleID, // roleID is already a uuid.UUID
		Details:    map[string]interface{}{"name": role.Name},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(fiber.Map{
		"message": "Role deleted successfully",
	})
}

// User management endpoints

// GetUsers returns list of users with filtering
// GET /api/organization/users
func (h *OrganizationHandler) GetUsers(c *fiber.Ctx) error {
	// Define response structure
	type UserResponse struct {
		ID           string             `json:"id"`
		Name         string             `json:"name"`
		Email        string             `json:"email"`
		EmployeeID   *string            `json:"employee_id"`
		DepartmentID *string            `json:"department_id,omitempty"`
		RoleIDs      []string           `json:"role_ids,omitempty"`
		Roles        []models.Role      `json:"roles,omitempty"`
		ManagerID    *string            `json:"manager_id,omitempty"`
		Status       string             `json:"status"`
		AvatarURL    string             `json:"avatar_url,omitempty"`
		Department   *models.Department `json:"department,omitempty"`
		ManagerName  string             `json:"manager_name,omitempty"`
	}

	// First, get all users with their department and manager name
	var users []struct {
		models.User
		ManagerName string `json:"manager_name,omitempty"`
	}

	if err := h.db.
		Table("users").
		Select("users.*, m.name as manager_name").
		Joins("LEFT JOIN users m ON users.manager_id = m.id").
		Order("users.name").
		Preload("Department").
		Find(&users).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch users: " + err.Error(),
		})
	}

	// Collect all role IDs
	var allRoleIDs []string
	for _, user := range users {
		allRoleIDs = append(allRoleIDs, user.RoleIDs...)
	}

	// Get all roles in one query
	rolesMap := make(map[string]models.Role)
	if len(allRoleIDs) > 0 {
		var roles []models.Role
		if err := h.db.Where("id IN ?", allRoleIDs).Find(&roles).Error; err == nil {
			for _, role := range roles {
				rolesMap[role.ID] = role
			}
		}
	}

	// Prepare response
	response := make([]UserResponse, 0, len(users))
	for _, user := range users {
		// Get user's roles
		userRoles := make([]models.Role, 0, len(user.RoleIDs))
		for _, roleID := range user.RoleIDs {
			if role, exists := rolesMap[roleID]; exists {
				userRoles = append(userRoles, role)
			}
		}

		userResp := UserResponse{
			ID:           user.ID,
			Name:         user.Name,
			Email:        user.Email,
			EmployeeID:   user.EmployeeID,
			DepartmentID: user.DepartmentID,
			RoleIDs:      user.RoleIDs,
			Roles:        userRoles,
			ManagerID:    user.ManagerID,
			Status:       user.Status,
			Department:   user.Department,
			ManagerName:  user.ManagerName,
		}

		if user.Avatar != nil && *user.Avatar != "" {
			userResp.AvatarURL = fmt.Sprintf("/%s", filepath.ToSlash(*user.Avatar))
		}

		response = append(response, userResp)
	}

	return c.JSON(response)
}

// GetUser returns a single user
// GET /api/organization/users/:id
func (h *OrganizationHandler) GetUser(c *fiber.Ctx) error {
	// Parse and validate user ID
	userIDParam, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Define response structure
	type UserResponse struct {
		ID            string             `json:"id"`
		Name          string             `json:"name"`
		Email         string             `json:"email"`
		EmployeeID    *string            `json:"employee_id"`
		DepartmentID  *string            `json:"department_id,omitempty"`
		RoleIDs       []string           `json:"role_ids,omitempty"`
		Roles         []models.Role      `json:"roles,omitempty"`
		ManagerID     *string            `json:"manager_id,omitempty"`
		Status        string             `json:"status"`
		StartDate     *time.Time         `json:"start_date,omitempty"`
		EndDate       *time.Time         `json:"end_date,omitempty"`
		CreatedAt     time.Time          `json:"created_at"`
		UpdatedAt     time.Time          `json:"updated_at"`
		Department    *models.Department `json:"department,omitempty"`
		ManagerName   string             `json:"manager_name,omitempty"`
		AvatarURL     string             `json:"avatar_url,omitempty"`
		DirectReports []struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Email      string  `json:"email"`
			EmployeeID *string `json:"employee_id,omitempty"`
			Avatar     string  `json:"avatar,omitempty"`
			Status     string  `json:"status"`
		} `json:"direct_reports,omitempty"`
	}

	// Get user with manager name
	var result struct {
		models.User
		ManagerName string `json:"manager_name,omitempty"`
	}

	// First query to get user with manager name
	if err := h.db.Table("users").
		Select("users.*, m.name as manager_name").
		Joins("LEFT JOIN users m ON users.manager_id = m.id").
		Where("users.id = ?", userIDParam).
		First(&result).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch user: " + err.Error(),
		})
	}

	// Load department
	if err := h.db.Preload("Department").
		First(&result.User, "id = ?", userIDParam).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to load user relationships: " + err.Error(),
		})
	}

	// Get roles for the user
	var roles []models.Role
	if len(result.RoleIDs) > 0 {
		if err := h.db.Where("id IN ?", result.RoleIDs).Find(&roles).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to load user roles: " + err.Error(),
			})
		}
	}

	// Get direct reports
	var directReports []models.User
	if err := h.db.Model(&result.User).
		Select("id, name, email, employee_id, avatar, status").
		Where("manager_id = ?", result.ID).
		Find(&directReports).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to load direct reports: " + err.Error(),
		})
	}

	// Prepare direct reports response
	directReportsResponse := make([]struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Email      string  `json:"email"`
		EmployeeID *string `json:"employee_id,omitempty"`
		Avatar     string  `json:"avatar,omitempty"`
		Status     string  `json:"status"`
	}, 0)

	for _, dr := range directReports {
		report := struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Email      string  `json:"email"`
			EmployeeID *string `json:"employee_id,omitempty"`
			Avatar     string  `json:"avatar,omitempty"`
			Status     string  `json:"status"`
		}{
			ID:         dr.ID,
			Name:       dr.Name,
			Email:      dr.Email,
			EmployeeID: dr.EmployeeID,
			Status:     dr.Status,
		}

		if dr.Avatar != nil && *dr.Avatar != "" {
			report.Avatar = "/" + filepath.ToSlash(*dr.Avatar)
		}

		directReportsResponse = append(directReportsResponse, report)
	}

	// Prepare the response
	response := UserResponse{
		ID:            result.ID,
		Name:          result.Name,
		Email:         result.Email,
		EmployeeID:    result.EmployeeID,
		DepartmentID:  result.DepartmentID,
		RoleIDs:       result.RoleIDs,
		Roles:         roles,
		ManagerID:     result.ManagerID,
		Status:        result.Status,
		CreatedAt:     result.CreatedAt,
		UpdatedAt:     result.UpdatedAt,
		Department:    result.Department,
		ManagerName:   result.ManagerName,
		DirectReports: directReportsResponse,
	}

	// Add avatar URL if exists
	if result.User.Avatar != nil && *result.User.Avatar != "" {
		response.AvatarURL = "/" + filepath.ToSlash(*result.User.Avatar)
	}

	return c.JSON(response)
}
func (h *OrganizationHandler) GetManagers(c *fiber.Ctx) error {
	var managers []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	// Get users who are managers (have direct reports)
	if err := h.db.Model(&models.User{}).
		Select("DISTINCT users.id, users.name").
		Joins("JOIN users AS u2 ON users.id = u2.manager_id").
		Where("users.status = ?", "active").
		Order("users.name").
		Find(&managers).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch managers: " + err.Error(),
		})
	}

	return c.JSON(managers)
}

func (h *OrganizationHandler) UpdateUser(c *fiber.Ctx) error {
	userIDParam, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid user ID",
		})
	}

	// Define request structure
	type UpdateUserRequest struct {
		Name  string `json:"name" validate:"omitempty,min=2,max=100"`
		Email string `json:"email" validate:"omitempty,email"`
		//EmployeeID   *string        `json:"employee_id,omitempty"`
		DepartmentID *string        `json:"department_id,omitempty"`
		RoleIDs      pq.StringArray `json:"role_ids,omitempty"`
		ManagerID    *string        `json:"manager_id,omitempty"`
		Status       string         `json:"status" validate:"omitempty,oneof=active inactive pending"`
		StartDate    time.Time      `json:"start_date,omitempty"`
		EndDate      time.Time      `json:"end_date,omitempty"`
	}

	var req UpdateUserRequest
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

	// Start a transaction
	tx := h.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Get the user
	var user models.User
	if err := tx.First(&user, "id = ?", userIDParam).Error; err != nil {
		tx.Rollback()
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	// Check if the user name already exists
	if req.Name != "" && req.Name != user.Name {
		var existingUser models.User
		if err := tx.Where("name = ?", req.Name).First(&existingUser).Error; err == nil {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": "User with this name already exists",
			})
		} else if err != gorm.ErrRecordNotFound {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing user",
			})
		}
		user.Name = req.Name
	}

	// Update email if provided
	if req.Email != "" && req.Email != user.Email {
		user.Email = req.Email
	}

	// Update employee ID if provided
	//if req.EmployeeID != nil {
	//	user.EmployeeID = req.EmployeeID
	//}

	// Update department if provided
	if req.DepartmentID != nil {
		var department models.Department
		if err := tx.First(&department, "id = ?", *req.DepartmentID).Error; err != nil {
			tx.Rollback()
			if err == gorm.ErrRecordNotFound {
				return c.Status(404).JSON(fiber.Map{
					"error": "Department not found",
				})
			}
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to fetch department",
			})
		}
		user.DepartmentID = req.DepartmentID
	}

	// Update roles if provided
	// Update roles if provided
	if req.RoleIDs != nil && len(req.RoleIDs) > 0 {
		// Convert pq.StringArray to a slice of strings
		roleIDs := make([]string, len(req.RoleIDs))
		copy(roleIDs, req.RoleIDs)

		// Check if all roles exist using ANY operator with pq.Array
		var roleCount int64
		if err := tx.Model(&models.Role{}).
			Where("id = ANY(?)", pq.Array(roleIDs)).
			Count(&roleCount).Error; err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to validate roles: " + err.Error(),
			})
		}

		// Verify all roles exist
		if int(roleCount) != len(roleIDs) {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": "One or more role IDs are invalid",
			})
		}

		// Update user's roles
		user.RoleIDs = req.RoleIDs
	}

	// Update manager if provided
	if req.ManagerID != nil {
		if *req.ManagerID == user.ID {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": "User cannot be their own manager",
			})
		}

		var manager models.User
		if err := tx.First(&manager, "id = ?", *req.ManagerID).Error; err != nil {
			tx.Rollback()
			if err == gorm.ErrRecordNotFound {
				return c.Status(404).JSON(fiber.Map{
					"error": "Manager not found",
				})
			}
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to fetch manager",
			})
		}
		user.ManagerID = req.ManagerID
	}

	// Update status if provided
	if req.Status != "" {
		user.Status = req.Status
	}

	// Save the updated user
	if err := tx.Save(&user).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update user: " + err.Error(),
		})
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}

	// Fetch the updated user with relationships
	var updatedUser models.User
	if err := h.db.
		Preload("Department").
		First(&updatedUser, "id = ?", userIDParam).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch updated user",
		})
	}

	// Get roles for the user
	var roles []models.Role
	if len(updatedUser.RoleIDs) > 0 {
		if err := h.db.Where("id = ANY(?)", pq.Array(updatedUser.RoleIDs)).Find(&roles).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to load user roles: " + err.Error(),
			})
		}
	}

	// Prepare the response
	type UserResponse struct {
		models.User
		Roles     []models.Role `json:"roles,omitempty"`
		AvatarURL string        `json:"avatar_url,omitempty"`
	}

	response := UserResponse{
		User:  updatedUser,
		Roles: roles, // This is where we include the roles in the response
	}

	if updatedUser.Avatar != nil && *updatedUser.Avatar != "" {
		response.AvatarURL = "/" + filepath.ToSlash(*updatedUser.Avatar)
	}

	return c.JSON(response)
}

// DeleteUser deletes a user
// DELETE /api/organization/users/:id
func (h *OrganizationHandler) DeleteUser(c *fiber.Ctx) error {
	// Get the ID of the user making the request
	currentUserID, ok := c.Locals("userID").(string)
	if !ok || currentUserID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Get the ID of the user to be deleted
	userID := c.Params("id")
	if userID == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "User ID is required",
		})
	}

	// Prevent users from deleting themselves
	if userID == currentUserID {
		return c.Status(403).JSON(fiber.Map{
			"error": "You cannot delete your own account",
		})
	}

	// Start a database transaction
	tx := h.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	// Delete related records in a transaction
	if err := tx.Where("user_id = ?", userID).Delete(&models.UserSession{}).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete user sessions",
		})
	}

	// Delete user from approval_request_approvers table
	if err := tx.Exec("DELETE FROM approval_request_approvers WHERE user_id = ?", userID).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to remove user from approval requests",
		})
	}

	// Check if the user exists
	var user models.User
	if err := tx.Where("id = ?", userID).First(&user).Error; err != nil {
		tx.Rollback()
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	// Check if the user has any active workflows or approvals
	var workflowCount int64
	if err := tx.Model(&models.Workflow{}).Where("created_by = ?", userID).Count(&workflowCount).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check user workflows",
		})
	}

	if workflowCount > 0 {
		tx.Rollback()
		return c.Status(400).JSON(fiber.Map{
			"error": "Cannot delete user with active workflows. Please reassign or complete them first.",
		})
	}

	// Delete related records in a transaction
	if err := tx.Where("user_id = ?", userID).Delete(&models.UserSession{}).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete user sessions",
		})
	}

	// Soft delete the user (sets deleted_at timestamp)
	if err := tx.Delete(&models.User{}, "id = ?", userID).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete user: " + err.Error(),
		})
	}
	parseUserID, err := uuid.Parse(userID)
	if err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to parse user ID: " + err.Error(),
		})
	}
	// Create audit log
	auditLog := models.AuditLog{
		UserID:     &currentUserID,
		Action:     "delete",
		Resource:   "user",
		ResourceID: &parseUserID,
		Details:    map[string]interface{}{"email": user.Email, "name": user.Name},
		IPAddress:  utils.StringPtr(c.IP()),
		UserAgent:  utils.StringPtr(c.Get("User-Agent")),
	}

	if err := tx.Create(&auditLog).Error; err != nil {
		tx.Rollback()
		log.Printf("Failed to create audit log: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "User deleted, but failed to create audit log",
		})
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to complete user deletion",
		})
	}

	return c.Status(200).JSON(fiber.Map{
		"message": "User deleted successfully",
	})
}

// ExportOrganizationalStructure exports the complete organizational structure
// GET /api/organization/export
func (h *OrganizationHandler) ExportOrganizationalStructure(c *fiber.Ctx) error {
	userID := c.Locals("userID").(uuid.UUID)

	// Fetch all organizational data
	var departments []models.Department
	var roles []models.Role
	var users []models.User

	if err := h.db.Preload("Manager").Preload("Parent").Find(&departments).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch departments",
		})
	}

	if err := h.db.Preload("Department").Find(&roles).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch roles",
		})
	}

	if err := h.db.Preload("Department").Preload("Role").Preload("Manager").Find(&users).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch users",
		})
	}

	// Remove passwords from users
	for i := range users {
		users[i].Password = ""
	}

	// Build export structure
	exportData := map[string]interface{}{
		"departments": departments,
		"roles":       roles,
		"users":       users,
		"lastUpdated": time.Now(),
		"version":     "1.0.0",
	}

	// Create audit log
	userIDStr := userID.String()
	auditLog := models.AuditLog{
		UserID:   &userIDStr,
		Action:   "export",
		Resource: "organizational_structure",
		Details: map[string]interface{}{
			"departments_count": len(departments),
			"roles_count":       len(roles),
			"users_count":       len(users),
		},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	// Set download headers
	c.Set("Content-Type", "application/json")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=organizational-structure-%s.json",
		time.Now().Format("2006-01-02")))

	return c.JSON(exportData)
}

// ImportOrganizationalStructure imports organizational structure
// POST /api/organization/import
func (h *OrganizationHandler) ImportOrganizationalStructure(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)

	var importData struct {
		Departments []models.Department `json:"departments"`
		Roles       []models.Role       `json:"roles"`
		Users       []models.User       `json:"users"`
	}

	if err := c.BodyParser(&importData); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Start transaction
	tx := h.db.Begin()

	// Import departments
	for _, dept := range importData.Departments {
		if err := tx.Create(&dept).Error; err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error":   "Failed to import departments",
				"details": err.Error(),
			})
		}
	}

	// Import roles
	for _, role := range importData.Roles {
		if err := tx.Create(&role).Error; err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error":   "Failed to import roles",
				"details": err.Error(),
			})
		}
	}

	// Import users (with password hashing if provided)
	for _, user := range importData.Users {
		if user.Password != "" {
			// Hash password if provided
			hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
			if err != nil {
				tx.Rollback()
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to hash user password",
				})
			}
			user.Password = string(hashedPassword)
		}

		if err := tx.Create(&user).Error; err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error":   "Failed to import users",
				"details": err.Error(),
			})
		}
	}

	tx.Commit()

	// Create audit log
	auditLog := models.AuditLog{
		UserID:   &userID,
		Action:   "import",
		Resource: "organizational_structure",
		Details: map[string]interface{}{
			"departments_imported": len(importData.Departments),
			"roles_imported":       len(importData.Roles),
			"users_imported":       len(importData.Users),
		},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(fiber.Map{
		"message": "Organizational structure imported successfully",
		"imported": fiber.Map{
			"departments": len(importData.Departments),
			"roles":       len(importData.Roles),
			"users":       len(importData.Users),
		},
	})
}

// GetOrganizationalStats returns organizational statistics
// GET /api/organization/stats
func (h *OrganizationHandler) GetOrganizationalStats(c *fiber.Ctx) error {
	var stats struct {
		TotalDepartments       int64 `json:"total_departments"`
		TotalRoles             int64 `json:"total_roles"`
		TotalUsers             int64 `json:"total_users"`
		ActiveUsers            int64 `json:"active_users"`
		InactiveUsers          int64 `json:"inactive_users"`
		DepartmentLevels       int   `json:"department_levels"`
		UsersWithoutManager    int64 `json:"users_without_manager"`
		UsersWithoutDepartment int64 `json:"users_without_department"`
		UsersWithoutRole       int64 `json:"users_without_role"`
	}

	// Get counts
	h.db.Model(&models.Department{}).Count(&stats.TotalDepartments)
	h.db.Model(&models.Role{}).Count(&stats.TotalRoles)
	h.db.Model(&models.User{}).Count(&stats.TotalUsers)
	h.db.Model(&models.User{}).Where("status = 'active'").Count(&stats.ActiveUsers)
	h.db.Model(&models.User{}).Where("status != 'active'").Count(&stats.InactiveUsers)
	h.db.Model(&models.User{}).Where("manager_id IS NULL").Count(&stats.UsersWithoutManager)
	h.db.Model(&models.User{}).Where("department_id IS NULL").Count(&stats.UsersWithoutDepartment)
	h.db.Model(&models.User{}).Where("role_ids IS NULL").Count(&stats.UsersWithoutRole)

	// Get max department level
	var maxLevel sql.NullInt64
	h.db.Model(&models.Department{}).Select("MAX(level)").Row().Scan(&maxLevel)
	if maxLevel.Valid {
		stats.DepartmentLevels = int(maxLevel.Int64)
	}

	return c.JSON(stats)
}
