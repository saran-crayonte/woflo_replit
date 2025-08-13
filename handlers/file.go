package handlers

import (
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"woflo/config"
	"woflo/database"
	"woflo/models"
	"woflo/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// FileHandler handles file upload and management operations
// Frontend usage: Used in ApprovalRequestForm and ApprovalDetail for file attachments
type FileHandler struct {
	db *gorm.DB
}

func NewFileHandler() *FileHandler {
	return &FileHandler{
		db: database.GetDB(),
	}
}

const (
	MaxAvatarSize = 2 << 20 // 2MB
	AvatarPath    = "avatars"
)

// UploadFile handles file uploads for approval requests
// POST /api/files/upload
func (h *FileHandler) UploadFile(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	form, err := c.MultipartForm()
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Failed to parse form data",
		})
	}

	requestID := c.FormValue("request_id")
	if requestID == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "request_id is required",
		})
	}

	// Begin transaction
	tx := h.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var approvalRequest models.ApprovalRequest
	if err := tx.Where("id = ?", requestID).First(&approvalRequest).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval request",
		})
	}

	if approvalRequest.ID == uuid.Nil {
		tx.Rollback()
		return c.Status(404).JSON(fiber.Map{
			"error": "Approval request not found",
		})
	}

	var approvalFields []models.ApprovalField
	if err := tx.Where("approval_type_id = ? AND type = 'file'", approvalRequest.ApprovalTypeID).Find(&approvalFields).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval fields",
		})
	}

	if len(approvalFields) == 0 {
		tx.Rollback()
		return c.Status(404).JSON(fiber.Map{
			"error": "No file fields found for the approval request",
		})
	}

	files := form.File["files"]
	if len(files) == 0 {
		tx.Rollback()
		return c.Status(400).JSON(fiber.Map{
			"error": "No files provided",
		})
	}

	cfg := config.AppConfig
	uploadDir := filepath.Join(cfg.UploadPath, "approval-requests", requestID)
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create upload directory",
		})
	}

	var uploadedFiles []models.ApprovalRequestFile

	for _, file := range files {
		if file.Size > cfg.MaxFileSize {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": fmt.Sprintf("File %s exceeds maximum size limit", file.Filename),
			})
		}

		valid := false
		fileExt := strings.ToLower(filepath.Ext(file.Filename))
		for _, field := range approvalFields {
			for _, fileType := range strings.Split(field.FileType, "|") {
				if fileExt == strings.ToLower(strings.TrimPrefix(fileType, ".")) || fileExt == strings.ToLower(fileType) {
					valid = true
					break
				}
			}
			if valid {
				break
			}
		}
		if !valid {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": fmt.Sprintf("File type %s is not allowed", fileExt),
			})
		}

		fileName := fmt.Sprintf("%s%s", uuid.New().String(), fileExt)
		filePath := filepath.Join(uploadDir, fileName)

		if err := c.SaveFile(file, filePath); err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error": fmt.Sprintf("Failed to save file %s", file.Filename),
			})
		}
		reqID, err := uuid.Parse(requestID)
		if err != nil {
			tx.Rollback()
			return c.Status(400).JSON(fiber.Map{
				"error": "Invalid request_id",
			})
		}
		record := models.ApprovalRequestFile{
			ApprovalRequestID: reqID,
			FileName:          fileName,
			OriginalName:      file.Filename,
			FilePath:          filePath,
			FileSize:          file.Size,
			MimeType:          h.getMimeType(file),
			UploadedBy:        userID,
		}

		if err := tx.Create(&record).Error; err != nil {
			os.Remove(filePath)
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to save file record",
			})
		}
		uploadedFiles = append(uploadedFiles, record)
	}

	models.CreateAuditLog(tx, &userID, "upload", "approval_request_file", nil,
		map[string]interface{}{
			"approval_request_id": requestID,
			"files_count":         len(uploadedFiles),
		},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	if err := tx.Commit().Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Transaction commit failed",
		})
	}

	return c.Status(201).JSON(fiber.Map{
		"message": "Files uploaded successfully",
		"files":   uploadedFiles,
	})
}

//func (h *FileHandler) UploadFile(c *fiber.Ctx) error {
//	userID, ok := c.Locals("userID").(string)
//	if !ok || userID == "" {
//		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
//			"error": "Unauthorized: User ID not found in context",
//		})
//	}
//
//	// Parse multipart form
//	form, err := c.MultipartForm()
//	if err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "Failed to parse form data",
//		})
//	}
//
//	approvalTitle := c.FormValue("approval_title")
//	if approvalTitle == "" {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "approval_title is required",
//		})
//	}
//
//	// Verify approval request exists
//	var approvalType models.ApprovalType
//	if err := h.db.Where("name = ?", approvalTitle).First(&approvalType).Error; err != nil {
//		return c.Status(404).JSON(fiber.Map{
//			"error": "Approval type not found",
//		})
//	}
//
//	//find the field types from approval fields using approval type id
//	var approvalFields []models.ApprovalField
//	if err := h.db.Where("approval_type_id = ? AND type = 'file'", approvalType.ID).Find(&approvalFields).Error; err != nil {
//		return c.Status(404).JSON(fiber.Map{
//			"error": "Approval fields not found",
//		})
//	}
//
//	files := form.File["files"]
//	if len(files) == 0 {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "No files provided",
//		})
//	}
//
//	var uploadedFiles []models.ApprovalRequestFile
//	cfg := config.AppConfig
//
//	// Create upload directory if it doesn't exist
//	uploadDir := filepath.Join(cfg.UploadPath, "approval-requests", approvalTitle)
//	if err := os.MkdirAll(uploadDir, 0755); err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to create upload directory",
//		})
//	}
//
//	for _, file := range files {
//		// Open the uploaded file
//		//f, err := file.Open()
//		//if err != nil {
//		//	return c.Status(500).JSON(fiber.Map{
//		//		"error": fmt.Sprintf("Failed to open file %s", file.Filename),
//		//	})
//		//}
//		//defer f.Close()
//		//
//		//isBin, err := isBinaryMultipartFile(f)
//		//if err != nil {
//		//	return c.Status(500).JSON(fiber.Map{
//		//		"error": "Failed to determine binaryfile type",
//		//	})
//		//}
//
//		//if isBin {
//		//	return c.Status(400).JSON(fiber.Map{
//		//		"error": fmt.Sprintf("Binary File %s is not allowed", file.Filename),
//		//	})
//		//}
//
//		// Validate file size
//		if file.Size > cfg.MaxFileSize {
//			return c.Status(400).JSON(fiber.Map{
//				"error": fmt.Sprintf("File %s exceeds maximum size limit", file.Filename),
//			})
//		}
//
//		// Validate if uploaded file is allowed in approval fields
//		valid := false
//		fileExt := strings.ToLower(filepath.Ext(file.Filename))
//		for _, approvalField := range approvalFields {
//			fileTypes := strings.Split(approvalField.FileType, "|")
//			for _, fileType := range fileTypes {
//				// Normalize both to ".ext" format
//				normalized := fileType
//				if !strings.HasPrefix(fileType, ".") {
//					normalized = "." + fileType
//				}
//				if fileExt == strings.ToLower(normalized) {
//					valid = true
//					break
//				}
//			}
//			if valid {
//				break
//			}
//		}
//
//		if !valid {
//			return c.Status(400).JSON(fiber.Map{
//				"error": fmt.Sprintf("File type %s is not allowed", fileExt),
//			})
//		}
//
//		// Generate unique filename
//		ext := filepath.Ext(file.Filename)
//		fileName := fmt.Sprintf("%s%s", uuid.New().String(), ext)
//		filePath := filepath.Join(uploadDir, fileName)
//
//		// Save file
//		if err := c.SaveFile(file, filePath); err != nil {
//			return c.Status(500).JSON(fiber.Map{
//				"error": fmt.Sprintf("Failed to save file %s", file.Filename),
//			})
//		}
//
//		// No need to parse user ID to UUID, using string directly
//
//		// Create file record
//		fileRecord := models.ApprovalRequestFile{
//			Title:        approvalTitle,
//			FileName:     fileName,
//			OriginalName: file.Filename,
//			FilePath:     filePath,
//			FileSize:     file.Size,
//			MimeType:     h.getMimeType(file),
//			UploadedBy:   userID, // Using string user ID directly
//		}
//
//		if err := h.db.Create(&fileRecord).Error; err != nil {
//			// Clean up uploaded file on database error
//			os.Remove(filePath)
//			return c.Status(500).JSON(fiber.Map{
//				"error": "Failed to save file record",
//			})
//		}
//
//		uploadedFiles = append(uploadedFiles, fileRecord)
//	}
//
//	// Create audit log
//	models.CreateAuditLog(h.db, &userID, "upload", "approval_request_file", nil,
//		map[string]interface{}{
//			"approval_request_title": approvalTitle,
//			"files_count":            len(uploadedFiles),
//		},
//		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
//
//	return c.Status(201).JSON(fiber.Map{
//		"message": "Files uploaded successfully",
//		"files":   uploadedFiles,
//	})
//}

// GetFile serves uploaded files
// GET /api/files/:id
func (h *FileHandler) GetFile(c *fiber.Ctx) error {
	fileID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid file ID",
		})
	}

	var file models.ApprovalRequestFile
	if err := h.db.Where("id = ?", fileID).First(&file).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "File not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch file",
		})
	}

	// Check if file exists on disk
	if _, err := os.Stat(file.FilePath); os.IsNotExist(err) {
		return c.Status(404).JSON(fiber.Map{
			"error": "File not found on disk",
		})
	}

	// Set headers
	c.Set("Content-Type", file.MimeType)
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", file.OriginalName))

	return c.SendFile(file.FilePath)
}

// GetAllFiles retrieves all files for a given approval request title
// GET /api/files/title
//func (h *FileHandler) GetAllFiles(c *fiber.Ctx) error {
//
//	if err := c.BodyParser(&req_title); err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "Invalid request body",
//		})
//	}
//
//	title := req_title.Title
//
//	var files []models.ApprovalRequestFile
//	if err := h.db.Where("title = ?", title).Find(&files).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch files",
//		})
//	}
//
//	if len(files) == 0 {
//		return c.Status(404).JSON(fiber.Map{
//			"error": "No files found for the given title",
//			"files": []string{},
//			"count": 0,
//		})
//	}
//
//	// Prepare response with file details
//	fileDetails := make([]fiber.Map, 0, len(files))
//	for _, file := range files {
//		fileDetails = append(fileDetails, fiber.Map{
//			"id":            file.ID,
//			"title":         file.Title,
//			"file_name":     file.FileName,
//			"original_name": file.OriginalName,
//			"file_size":     file.FileSize,
//			"mime_type":     file.MimeType,
//			"uploaded_by":   file.UploadedBy,
//			"uploaded_at":   file.CreatedAt,
//			"url":           fmt.Sprintf("/api/files/%s", file.ID), // URL to download the file
//		})
//	}
//
//	return c.JSON(fiber.Map{
//		"files": fileDetails,
//		"count": len(fileDetails),
//	})
//}

// DeleteFile removes an uploaded file
// DELETE /api/files/:id
func (h *FileHandler) DeleteFile(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	fileID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid file ID",
		})
	}

	var file models.ApprovalRequestFile
	if err := h.db.Where("id = ?", fileID).First(&file).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "File not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch file",
		})
	}

	// Check if user is the owner of the file or has admin permissions
	if file.UploadedBy != userID {
		// Check if user has admin permissions through their role
		var user models.User
		if err := h.db.Where("id = ?", userID).First(&user).Error; err != nil {
			return c.Status(403).JSON(fiber.Map{
				"error": "Insufficient permissions to delete this file",
			})
		}
		//
		//// Check if user has admin role (level 0 is typically admin)
		//if user.Role == nil || user.Role.Level != 0 {
		//	return c.Status(403).JSON(fiber.Map{
		//		"error": "Insufficient permissions to delete this file",
		//	})
		//}
	}

	// Check if file exists on disk
	if _, err := os.Stat(file.FilePath); os.IsNotExist(err) {
		return c.Status(404).JSON(fiber.Map{
			"error": "File not found on disk",
		})
	}

	// Delete file from disk
	if err := os.Remove(file.FilePath); err != nil && !os.IsNotExist(err) {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete file from disk",
		})
	}

	// Delete file record from database
	if err := h.db.Delete(&file).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete file record",
		})
	}

	// Create audit log
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     "delete",
		Resource:   "approval_request_file",
		ResourceID: &fileID,
		Details: map[string]interface{}{
			"original_name":          file.OriginalName,
			"approval_request_title": file.ApprovalRequestID,
		},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
	}
	if err := h.db.Create(&auditLog).Error; err != nil {
		log.Printf("Failed to create audit log: %v", err)
	}

	return c.JSON(fiber.Map{
		"message": "File deleted successfully",
	})
}

// Helper methods

//// isAllowedFileType checks if the file type is allowed
//func isAllowedFileType(ext string) bool {
//	allowedExtensions := []string{
//		".pdf", ".csv", ".json", ".xml",
//		".jpg", ".jpeg", ".png", ".gif",
//	}
//
//	//ext := strings.ToLower(filepath.Ext(filename))
//	return utils.Contains(allowedExtensions, ext)
//}

// getMimeType determines the MIME type of uploaded file
func (h *FileHandler) getMimeType(file *multipart.FileHeader) string {
	ext := strings.ToLower(filepath.Ext(file.Filename))

	mimeTypes := map[string]string{
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".xls":  "application/vnd.ms-excel",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".ppt":  "application/vnd.ms-powerpoint",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		".txt":  "text/plain",
		".csv":  "text/csv",
		".json": "application/json",
		".xml":  "application/xml",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".gif":  "image/gif",
		".bmp":  "image/bmp",
		".webp": "image/webp",
		".zip":  "application/zip",
		".rar":  "application/x-rar-compressed",
		".7z":   "application/x-7z-compressed",
	}

	if mimeType, exists := mimeTypes[ext]; exists {
		return mimeType
	}

	return "application/octet-stream"
}

func isBinaryMultipartFile(file multipart.File) (bool, error) {
	const maxBytesToCheck = 8000
	buffer := make([]byte, maxBytesToCheck)

	// Read the first few bytes
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return false, err
	}

	// Reset the read pointer for further processing (important!)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false, err
	}

	return isBinary(buffer[:n]), nil
}

func isBinary(data []byte) bool {
	// Heuristic: if more than 30% of the first 8k bytes are non-printable, treat it as binary
	nonPrintable := 0
	total := len(data)

	for _, b := range data {
		if b == 0 {
			// Null byte is a strong indicator
			return true
		}
		if b < 7 || (b > 13 && b < 32) || b > 126 {
			nonPrintable++
		}
	}

	return float64(nonPrintable)/float64(total) > 0.3
}

// UploadAvatar handles avatar uploads
// POST /api/files/avatar/users
func (h *FileHandler) UploadAvatar(c *fiber.Ctx) error {
	// 1. Get user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	userId := c.FormValue("user_id")
	if userId == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "user_id required",
		})
	}

	// 2. Get uploaded file
	file, err := c.FormFile("avatar")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No file uploaded",
		})
	}

	//check if user exists
	var user models.User
	if err := h.db.Where("id = ?", userId).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	// 3. Validate file size
	if file.Size > MaxAvatarSize {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("File too large. Maximum size is %dMB", MaxAvatarSize/(1<<20)),
		})
	}

	// 4. Validate file type
	if !isImageFile(file) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid file type. Only JPG, PNG, GIF, and WebP images are allowed",
		})
	}

	// 5. Create upload directory if it doesn't exist
	uploadDir := filepath.Join("uploads", AvatarPath) // Use forward slashes
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		log.Printf("Failed to create upload directory: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to process upload",
		})
	}

	// Generate unique filename
	ext := filepath.Ext(file.Filename)
	filename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	filePath := filepath.Join(uploadDir, filename)

	// Save the file
	if err := c.SaveFile(file, filePath); err != nil {
		log.Printf("Failed to save file: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save file",
		})
	}

	// Update user's avatar in database with a clean path
	relativePath := filepath.ToSlash(filepath.Join(AvatarPath, filename)) // Use forward slashes
	if err := h.db.Model(&models.User{}).Where("id = ?", userId).Update("avatar", relativePath).Error; err != nil {
		// Clean up the uploaded file if database update fails
		os.Remove(filePath)
		log.Printf("Failed to update user avatar in DB: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update profile",
		})
	}

	// 9. Return success response
	return c.JSON(fiber.Map{
		"message": "Avatar uploaded successfully",
		"url":     fmt.Sprintf("/uploads/%s", strings.TrimPrefix(relativePath, "/")),
	})
}

// DeleteAvatar handles avatar deletion
// DELETE /api/files/avatar/users/:id
func (h *FileHandler) DeleteAvatar(c *fiber.Ctx) error {
	// 1. Get user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	userId, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user ID",
		})
	}

	// 2. Get current user to find the avatar path
	var user models.User
	if err := h.db.Select("id", "avatar").First(&user, "id = ?", userId).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	// 3. If user has an avatar, delete the file
	if user.Avatar != nil && *user.Avatar != "" {
		avatarPath := filepath.Join(config.AppConfig.UploadPath, *user.Avatar)
		if _, err := os.Stat(avatarPath); err == nil {
			if err := os.Remove(avatarPath); err != nil {
				log.Printf("Failed to delete avatar file: %v", err)
				// Continue even if file deletion fails
			}
		}
	}

	// 4. Clear the avatar field in the database
	if err := h.db.Model(&user).Update("avatar", nil).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to remove avatar",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Avatar removed successfully",
	})
}

func (h *FileHandler) GetAvatar(c *fiber.Ctx) error {
	// Get the requesting user's ID from context
	requestingUserID, ok := c.Locals("userID").(string)
	if !ok || requestingUserID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Invalid session",
		})
	}

	// Get the target user ID from URL params
	targetUserID := c.Params("id")
	if targetUserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "User ID is required",
		})
	}

	// Parse the UUID
	_, err := uuid.Parse(targetUserID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	var user models.User
	if err := h.db.Select("id", "avatar").First(&user, "id = ?", targetUserID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch user",
		})
	}

	if user.Avatar == nil || *user.Avatar == "" {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Avatar not found for this user",
		})
	}

	// Construct the full file path
	filePath := filepath.Join(config.AppConfig.UploadPath, *user.Avatar)

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Avatar file not found",
		})
	}

	// Get file extension to determine content type
	ext := strings.ToLower(filepath.Ext(filePath))
	var contentType string
	switch ext {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	case ".gif":
		contentType = "image/gif"
	default:
		contentType = "application/octet-stream"
	}

	// Set headers and serve the file
	c.Set("Content-Type", contentType)
	c.Set("Cache-Control", "public, max-age=86400") // Cache for 24 hours
	c.Set("Content-Disposition", fmt.Sprintf(`inline; filename="avatar%s"`, ext))

	return c.SendFile(filePath)
}

// Helper function to check if the file is an image
func isImageFile(file *multipart.FileHeader) bool {
	src, err := file.Open()
	if err != nil {
		return false
	}
	defer src.Close()

	// Read first 512 bytes to detect MIME type
	buffer := make([]byte, 512)
	if _, err = src.Read(buffer); err != nil && err != io.EOF {
		return false
	}

	// Detect MIME type
	mimeType := http.DetectContentType(buffer)
	allowedTypes := map[string]bool{
		"image/jpeg": true,
		"image/png":  true,
		"image/gif":  true,
		"image/webp": true,
	}

	return allowedTypes[mimeType]
}
