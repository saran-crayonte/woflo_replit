package handlers

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"log/slog"
	"woflo/database"
	"woflo/models"
)

type CurrencyCodeHandler struct {
	db     *gorm.DB
	logger *slog.Logger
}

func NewCurrencyCodeHandler() *CurrencyCodeHandler {
	return &CurrencyCodeHandler{
		db:     database.GetDB(),
		logger: slog.Default(),
	}
}

// CreateCurrencyCodeRequest represents the request body for creating a currency code
type CreateCurrencyCodeRequest struct {
	Currency string `json:"currency"`
}

// UpdateCurrencyCodeRequest represents the request body for updating a currency code
type UpdateCurrencyCodeRequest struct {
	Currency string `json:"currency"`
}

// CurrencyCodeResponse represents the response format for currency code
type CurrencyCodeResponse struct {
	Currency string `json:"currency"`
}

// CreateCurrencyCode creates a new currency code
// @Summary Create a new currency code
// @Description Create a new currency code with the given details
// @Tags currency-codes
// @Accept json
// @Produce json
// @Param input body CreateCurrencyCodeRequest true "Currency code details"
// @Success 201 {object} CurrencyCodeResponse
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/currency-codes [post]
func (h *CurrencyCodeHandler) CreateCurrencyCode(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var input CreateCurrencyCodeRequest
	if err := c.BodyParser(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	currency := models.CurrencyCode{
		Currency: input.Currency,
	}

	//create currency code
	if err := h.db.Create(&currency).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create currency code",
		})
	}

	return c.Status(200).JSON(currency)
}

// GetCurrencyCode retrieves a currency code by ID
// @Summary Get a currency code by ID
// @Description Get a currency code by its ID
// @Tags currency-codes
// @Produce json
// @Param id path int true "Currency Code ID"
// @Success 200 {object} CurrencyCodeResponse
// @Failure 404 {object} map[string]string
// @Router /api/currency-codes/{id} [get]
func (h *CurrencyCodeHandler) GetCurrencyCode(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	id := c.Params("id")

	var currency models.CurrencyCode

	if err := h.db.First(&currency, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Currency not found",
		})
	}

	return c.Status(200).JSON(currency)
}

// GetAllCurrencyCodes retrieves all currency codes
// @Summary Get all currency codes
// @Description Get a list of all currency codes
// @Tags currency-codes
// @Produce json
// @Success 200 {array} CurrencyCodeResponse
// @Router /api/currency-codes [get]
func (h *CurrencyCodeHandler) GetAllCurrencyCodes(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	//get all currency codes
	query := h.db.Model(&models.CurrencyCode{})
	var currencies []models.CurrencyCode
	if err := query.Find(&currencies).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch currency codes",
		})
	}

	var res []string
	for _, cu := range currencies {
		res = append(res, cu.Currency)
	}

	return c.Status(200).JSON(res)
}

// UpdateCurrencyCode updates an existing currency code
// @Summary Update a currency code
// @Description Update an existing currency code
// @Tags currency-codes
// @Accept json
// @Produce json
// @Param id path int true "Currency Code ID"
// @Param input body UpdateCurrencyCodeRequest true "Updated currency code details"
// @Success 200 {object} CurrencyCodeResponse
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/currency-codes/{id} [put]
func (h *CurrencyCodeHandler) UpdateCurrencyCode(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	id := c.Params("id")

	var input UpdateCurrencyCodeRequest
	if err := c.BodyParser(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	var currencyData models.CurrencyCode
	if err := h.db.First(&currencyData, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Currency not found",
		})
	}

	// Update fields if they are provided in the request
	updates := map[string]interface{}{}
	if input.Currency != "" {
		updates["currency"] = input.Currency
	}

	// Update the currency code
	if err := h.db.Model(&currencyData).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update approval field",
		})
	}

	return c.Status(200).JSON(currencyData)
}

// DeleteCurrencyCode deletes a currency code
// @Summary Delete a currency code
// @Description Delete a currency code by its ID
// @Tags currency-codes
// @Produce json
// @Param id path int true "Currency Code ID"
// @Success 204
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/currency-codes/{id} [delete]
func (h *CurrencyCodeHandler) DeleteCurrencyCode(c *fiber.Ctx) error {
	id := c.Params("id")

	var currency models.CurrencyCode
	if err := h.db.First(&currency, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Currency not found",
		})
	}

	if err := h.db.Delete(&currency).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete currency",
		})
	}

	return c.Status(200).JSON(fiber.Map{
		"message": "Currency deleted successfully",
	})
}
