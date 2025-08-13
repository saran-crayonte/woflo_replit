package routes

import (
	"woflo/database"
	"woflo/handlers"
	"woflo/middleware"
	"woflo/models"

	"github.com/gofiber/fiber/v2"
	"log/slog"
)

// SetupRoutes configures all API routes
func SetupRoutes(api fiber.Router, logger *slog.Logger) {
	// Initialize handlers
	authHandler := handlers.NewAuthHandler()
	workflowHandler := handlers.NewWorkflowHandler()
	organizationHandler := handlers.NewOrganizationHandler()
	credentialHandler := handlers.NewCredentialHandler()
	executionHandler := handlers.NewExecutionHandler(logger)
	approvalHandler := handlers.NewApprovalHandler(executionHandler)
	adminHandler := handlers.NewAdminHandler()
	nodeTypeHandler := handlers.NewNodeTypeHandler()
	nodeConfigHandler := handlers.NewNodeConfigHandler()
	credentialConfigHandler := handlers.NewCredentialConfigHandler()
	fileHandler := handlers.NewFileHandler()
	currencyCodeHandler := handlers.NewCurrencyCodeHandler()
	mailTemplateHandler := handlers.NewMailTemplateHandler(database.GetDB())

	// Authentication routes (public)
	auth := api.Group("/auth")
	auth.Post("/register", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), authHandler.Register)
	auth.Post("/login", authHandler.Login)
	auth.Post("/refresh", authHandler.RefreshToken)

	// Protected authentication routes
	auth.Use(middleware.AuthMiddleware)
	auth.Post("/logout", authHandler.Logout)
	auth.Get("/me", authHandler.Me)
	auth.Post("/change-password", authHandler.ChangePassword)

	// Script routes (protected)
	scriptHandler := handlers.NewScriptHandler(database.GetDB())
	scripts := api.Group("/scripts", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	scripts.Post("/", scriptHandler.CreateScript)
	scripts.Get("/", scriptHandler.ListScripts)
	scripts.Get("/:id", scriptHandler.GetScript)
	scripts.Put("/:id", scriptHandler.UpdateScript)
	scripts.Delete("/:id", scriptHandler.DeleteScript)
	scripts.Post("/:id/execute", scriptHandler.ExecuteScript)

	// Workflow routes (protected)
	workflows := api.Group("/workflows", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	workflows.Get("/", workflowHandler.GetWorkflows)
	workflows.Post("/", workflowHandler.CreateWorkflow)
	workflows.Get("/:id", workflowHandler.GetWorkflow)
	workflows.Put("/:id", workflowHandler.UpdateWorkflow)
	//workflows.Patch("/:id/status", workflowHandler.UpdateWorkflowStatus)
	workflows.Delete("/:id", workflowHandler.DeleteWorkflow)

	// Workflow nodes
	workflows.Post("/:id/nodes", workflowHandler.CreateNode)
	workflows.Get("/:id/nodes/:nodeId", workflowHandler.GetNode)
	workflows.Put("/:id/nodes/:nodeId", workflowHandler.UpdateNode)
	workflows.Delete("/:id/nodes/:nodeId", workflowHandler.DeleteNode)

	// Workflow connections
	workflows.Get("/:id/connections", workflowHandler.GetConnections)
	workflows.Get("/:id/connections/:connectionId", workflowHandler.GetConnection)
	workflows.Post("/:id/connections", workflowHandler.CreateConnection)
	workflows.Put("/:id/connections/:connectionId", workflowHandler.UpdateConnection)
	workflows.Delete("/:id/connections/:connectionId", workflowHandler.DeleteConnection)

	// Organization routes (protected)
	org := api.Group("/organization", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))

	// Department management
	org.Get("/departments", organizationHandler.GetDepartments)
	org.Get("/departments/:id", organizationHandler.GetDepartment)
	org.Get("/managers/departments/", organizationHandler.GetDepartmentManagers)
	org.Post("/departments", organizationHandler.CreateDepartment)
	org.Put("/departments/:id", organizationHandler.UpdateDepartment)
	org.Delete("/departments/:id", organizationHandler.DeleteDepartment)

	// Role management
	org.Get("/roles", organizationHandler.GetRoles)
	org.Get("/roles/:id", organizationHandler.GetRole)
	org.Get("/approve/roles", organizationHandler.GetRoleByApprove)
	org.Post("/roles", organizationHandler.CreateRole)
	org.Put("/roles/:id", organizationHandler.UpdateRole)
	org.Delete("/roles/:id", organizationHandler.DeleteRole)

	// User management
	org.Get("/users", organizationHandler.GetUsers)
	org.Get("/users/:id", organizationHandler.GetUser)
	org.Get("/managers/users", organizationHandler.GetManagers)
	org.Put("/users/:id", organizationHandler.UpdateUser)
	org.Delete("/users/:id", organizationHandler.DeleteUser)

	// Import/Export
	org.Get("/export", organizationHandler.ExportOrganizationalStructure)
	org.Post("/import", organizationHandler.ImportOrganizationalStructure)
	org.Get("/stats", organizationHandler.GetOrganizationalStats)

	// Approval routes (protected)
	approvals := api.Group("/approvals", middleware.AuthMiddleware)

	// Approval types
	approvals.Get("/types", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.GetApprovalTypes)
	approvals.Post("/types", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.CreateApprovalType)
	approvals.Put("/types/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.UpdateApprovalType)
	approvals.Delete("/types/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.DeleteApprovalType)
	approvals.Get("/types/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.GetApprovalType)
	approvals.Get("/types/:id/fields", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.GetApprovalFieldsByTypeID)
	approvals.Post("/types/:id/duplicate", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.DuplicateApprovalType)

	// Approval fields
	approvals.Post("/fields", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.CreateApprovalField)
	approvals.Get("/fields", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.GetApprovalFields)
	approvals.Get("/fields/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.GetApprovalField)
	approvals.Put("/order/fields", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.UpdateApprovalFieldsOrder)
	approvals.Put("/fields/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.UpdateApprovalField)
	approvals.Delete("/fields/:id", middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper), approvalHandler.DeleteApprovalField)

	//Approval Levels
	approvals.Get("/levels", approvalHandler.GetApprovalLevels)
	approvals.Post("/levels", approvalHandler.CreateApprovalLevel)
	approvals.Put("/levels/:id", approvalHandler.UpdateApprovalLevel)
	approvals.Delete("/levels/:id", approvalHandler.DeleteApprovalLevel)
	approvals.Get("/levels/:id", approvalHandler.GetApprovalLevel)

	// Approval requests
	approvals.Get("/requests", approvalHandler.GetApprovalRequests)
	approvals.Post("/requests", approvalHandler.CreateApprovalRequest)
	approvals.Get("/requests/:id", approvalHandler.GetApprovalRequest)
	approvals.Put("/requests/:id", approvalHandler.UpdateApprovalRequest)

	// Approval actions - all handled by CreateApprovalAction with different action types
	approvals.Post("/requests/:id/approve", func(c *fiber.Ctx) error {
		return approvalHandler.CreateApprovalAction(c, "approve")
	})
	approvals.Post("/requests/:id/reject", func(c *fiber.Ctx) error {
		return approvalHandler.CreateApprovalAction(c, "reject")
	})
	//approvals.Post("/requests/:id/request-changes", func(c *fiber.Ctx) error {
	//	return approvalHandler.CreateApprovalAction(c, "request_changes")
	//})
	approvals.Post("/requests/:id/comment", func(c *fiber.Ctx) error {
		return approvalHandler.CreateApprovalAction(c, "comment")
	})
	approvals.Get("/actions/:id", approvalHandler.GetApprovalActions)
	// User-specific approval endpoints
	approvals.Get("/my-approvals", approvalHandler.GetMyApprovals)
	approvals.Get("/stats", approvalHandler.GetApprovalStats)

	// Credential routes (protected)
	credentials := api.Group("/credentials", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	credentials.Get("/", credentialHandler.GetCredentials)
	credentials.Post("/", credentialHandler.CreateCredential)
	credentials.Get("/types/:credType", credentialHandler.GetCredentialTypes)
	credentials.Get("/:id", credentialHandler.GetCredential)
	credentials.Put("/:id", credentialHandler.UpdateCredential)
	credentials.Delete("/:id", credentialHandler.DeleteCredential)
	credentials.Post("/:id/test", credentialHandler.TestCredential)

	// Execution routes
	// Workflow executions (v1)
	executions := api.Group("/executions", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	executions.Get("/", executionHandler.GetExecutions)
	executions.Get("/:id", executionHandler.GetExecution)
	//executions.Get("/:id/nodes", executionHandler.GetNodeExecutions)
	//executions.Get("/:id/nodes/:nodeId/executions", executionHandler.GetNodeExecutionHistory)

	// Workflow executions (v2)
	//executionsV2 := api.Group("/v2/executions", middleware.AuthMiddleware)
	////executionsV2.Post("/workflows/:workflowID/start", executionV2Handler.StartWorkflow)
	//executionsV2.Get("/:executionID", executionV2Handler.GetWorkflowExecution)
	//executionsV2.Get("/:executionID/nodes", executionV2Handler.GetNodeExecutions)
	//executions.Post("/:id/retry", executionHandler.RetryExecution)
	//executions.Get("/:id/logs", executionHandler.GetExecutionLogs)
	//executions.Get("/stats", executionHandler.GetExecutionStats)
	executions.Post(":workflowID/test-node/:nodeID", executionHandler.TestNode)
	//executions.Post("/run/:workflowID", executionHandler.ExecuteWorkflow)

	// File upload routes (protected)
	files := api.Group("/files", middleware.AuthMiddleware)
	files.Post("/upload", fileHandler.UploadFile)
	files.Get("/:id", fileHandler.GetFile)
	files.Delete("/:id", fileHandler.DeleteFile)
	files.Post("/avatar/users", fileHandler.UploadAvatar)
	files.Delete("/avatar/users/:id", fileHandler.DeleteAvatar)

	// Admin routes (admin only)
	admin := api.Group("/admin", middleware.AuthMiddleware, middleware.AdminMiddleware)
	admin.Get("/stats", adminHandler.GetSystemStats)
	admin.Get("/users", adminHandler.GetAllUsers)
	admin.Put("/users/:id/status", adminHandler.UpdateUserStatus)
	admin.Get("/audit-logs", adminHandler.GetAuditLogs)
	admin.Get("/health", adminHandler.GetSystemHealth)
	admin.Get("/active-users", adminHandler.GetActiveUsers)
	admin.Get("/execution-metrics", adminHandler.GetExecutionMetrics)
	admin.Post("/cleanup", adminHandler.CleanupOldData)

	// NodeTypes Definitions
	nodeTypes := api.Group("/node-types", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	nodeTypes.Get("/", nodeTypeHandler.GetNodeTypes)
	nodeTypes.Get("/:type", nodeTypeHandler.GetNodeType)
	nodeTypes.Delete("/:type", nodeTypeHandler.DeleteNodeType)

	//NodeConfigs Definitions
	nodeConfigs := api.Group("/node-configs", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	nodeConfigs.Get("/", nodeConfigHandler.GetNodeConfigs)
	nodeConfigs.Get("/:node", nodeConfigHandler.GetNodeConfig)
	nodeConfigs.Delete("/:node", nodeConfigHandler.DeleteNodeConfig)

	// Mail Template routes
	mailTemplates := api.Group("/mail-templates", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	mailTemplates.Get("/", mailTemplateHandler.GetMailTemplates)
	mailTemplates.Post("/", mailTemplateHandler.CreateMailTemplate)
	mailTemplates.Get("/:id", mailTemplateHandler.GetMailTemplate)
	mailTemplates.Put("/:id", mailTemplateHandler.UpdateMailTemplate)
	mailTemplates.Delete("/:id", mailTemplateHandler.DeleteMailTemplate)

	credConfigs := api.Group("/cred-configs", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	credConfigs.Get("/", credentialConfigHandler.GetCredentialConfigs)

	// Currency code routes (protected)
	currencyCodes := api.Group("/currency-codes", middleware.AuthMiddleware, middleware.RequireUserType(models.UserTypeAdmin, models.UserTypeDeveloper))
	currencyCodes.Get("/", currencyCodeHandler.GetAllCurrencyCodes)
}

// Single Node Execution History
//executionHistoryHandler := handlers.NewExecutionHistoryHandler()
//executionHistory := api.Group("/execution-history")
//executionHistory.Get("/", executionHistoryHandler.GetExecutionHistory)
//executionHistory.Get("/:id", executionHistoryHandler.GetExecutionHistoryByID)
