package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// GetEnv retrieves an environment variable or returns a default value
func GetEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}
	return defaultValue
}

// EncryptAES encrypts plaintext using AES-GCM
func EncryptAES(key []byte, plaintext string) (string, error) {
	// Create a new Cipher Block from the key
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher block: %w", err)
	}

	// Create a new GCM - https://en.wikipedia.org/wiki/Galois/Counter_Mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Create a nonce. Nonce should be from crypto/rand
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt the data using AES-GCM
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), nil)

	// Combine the nonce and ciphertext
	encrypted := make([]byte, len(nonce)+len(ciphertext))
	copy(encrypted, nonce)
	copy(encrypted[len(nonce):], ciphertext)

	// Return as base64 encoded string
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

// DecryptAES decrypts data using AES-GCM
func DecryptAES(key []byte, encryptedData string) (string, error) {
	// Decode the base64 encoded data
	encrypted, err := base64.StdEncoding.DecodeString(encryptedData)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}

	// Create a new Cipher Block from the key
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher block: %w", err)
	}

	// Create a new GCM
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Check the encrypted data length
	if len(encrypted) < gcm.NonceSize() {
		return "", errors.New("encrypted data too short")
	}

	// Extract nonce and ciphertext
	nonce := encrypted[:gcm.NonceSize()]
	ciphertext := encrypted[gcm.NonceSize():]

	// Decrypt the data
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// GenerateRandomKey generates a random encryption key of the specified length
func GenerateRandomKey(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("key length must be positive")
	}

	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}

	return hex.EncodeToString(bytes), nil
}

// EncryptSensitive encrypts sensitive data if it's not already encrypted
func EncryptSensitive(data string) (string, error) {
	// Skip if already encrypted
	if strings.HasPrefix(data, "enc:") {
		return data, nil
	}

	key := []byte(GetEnv("ENCRYPTION_KEY", "thisis32bytekey_for_AES256!!!!OK"))
	encrypted, err := EncryptAES(key, data)
	if err != nil {
		return "", err
	}

	return "enc:" + encrypted, nil
}

// DecryptSensitive decrypts data if it's marked as encrypted
func DecryptSensitive(data string) (string, error) {
	// Skip if not encrypted
	if !strings.HasPrefix(data, "enc:") {
		return data, nil
	}

	key := []byte(GetEnv("ENCRYPTION_KEY", "thisis32bytekey_for_AES256!!!!OK"))
	return DecryptAES(key, data[4:]) // Remove 'enc:' prefix
}
