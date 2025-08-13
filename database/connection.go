package database

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"log"
	"woflo/utils"

	"woflo/config"
	"woflo/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func ConnectDatabase() {
	cfg := config.AppConfig

	dsn := cfg.GetDatabaseDSN()

	var err error
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})

	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	log.Println("Database connected successfully")

	// Auto-migrate all models
	err = AutoMigrate()
	if err != nil {
		log.Fatal("Failed to migrate database:", err)
	}

	log.Println("Database migrations completed successfully")

	// Initialize node types and configs
	err = InitDatabaseData()
	if err != nil {
		log.Fatal("Failed to initialize node types and configs:", err)
	}

	log.Println("Node types and configs initialized successfully")
}

func AutoMigrate() error {
	// Run standard migrations
	err := DB.AutoMigrate(
		// User Management
		&models.Department{},
		&models.Role{},
		&models.User{},

		// Workflow Management
		&models.Workflow{},
		&models.WorkflowNode{},
		&models.WorkflowConnection{},

		// New execution models
		&models.WorkflowExecution{},
		&models.NodeExecution{},

		// Approval Management
		&models.ApprovalType{},
		&models.ApprovalField{},
		&models.ApprovalLevel{},
		&models.ApprovalRequest{},
		&models.ApprovalAction{},
		&models.ApprovalRequestFile{},

		// Credential Management
		&models.Credential{},

		// Email Template
		&models.MailTemplate{},

		// Audit & History
		&models.AuditLog{},
		&models.UserSession{},

		// Configs
		&models.NodeType{},
		&models.NodeConfig{},
		&models.CredentialConfig{},

		// Webhooks
		&models.Webhook{},

		// Currency
		&models.CurrencyCode{},
	)

	if err != nil {
		return err
	}

	// Create indexes if they don't exist
	if !DB.Migrator().HasIndex("workflow_executions", "idx_workflow_executions_workflow_id") {
		DB.Exec("CREATE INDEX idx_workflow_executions_workflow_id ON workflow_executions(workflow_id)")
		DB.Exec("CREATE INDEX idx_workflow_executions_is_test ON workflow_executions(is_test)")
	}

	if !DB.Migrator().HasIndex("node_executions", "idx_node_executions_workflow_id") {
		if err := DB.Exec(`
			CREATE INDEX idx_node_executions_workflow_id ON node_executions(workflow_id);
			CREATE INDEX idx_node_executions_execution_id ON node_executions(execution_id);
			CREATE INDEX idx_node_executions_node_id ON node_executions(node_id);
			CREATE INDEX idx_node_executions_sequence ON node_executions(sequence);
			CREATE INDEX idx_node_executions_is_test ON node_executions(is_test);
		`).Error; err != nil {
			return err
		}
	}
	// Creating admin user
	newUser := models.User{}
	newUser.Name = "admin"
	newUser.Email = "admin@example.com"
	newUser.UserType = "admin"
	newUser.Status = "active"
	newUser.Password = "admin"
	newUser.EmployeeID = utils.StringPtr("EMP001")

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newUser.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	newUser.Password = string(hashedPassword)

	var existingUser models.User
	if err := DB.Where("name = ? AND email = ?", "admin", "admin@example.com").First(&existingUser).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Create admin user only if it doesn't exist
			if err := DB.Create(&newUser).Error; err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if existingUser.UserType == "" {
		existingUser.UserType = "admin"
		if err := DB.Save(&existingUser).Error; err != nil {
			return err
		}
	}
	// Add default currencies
	if err := models.AddDefaultCurrencies(DB); err != nil {
		return fmt.Errorf("failed to add default currencies: %v", err)
	}
	return nil
}

func GetDB() *gorm.DB {
	return DB
}

// Database health check
func HealthCheck() error {
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %v", err)
	}

	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %v", err)
	}

	return nil
}
