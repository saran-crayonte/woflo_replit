package utils

import (
	cRand "crypto/rand"
	"fmt"
	"math/big"
	"net/smtp"
	"os"
)

// GenerateRandomPassword generates a random password that meets the policy.
func GenerateRandomPassword() (string, error) {
	const (
		lower   = "abcdefghijklmnopqrstuvwxyz"
		upper   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		digits  = "0123456789"
		special = "!@#$%^&*()-_=+[]{}|;:,.<>?/"
		all     = lower + upper + digits + special
		length  = 16
	)

	result := make([]byte, length)

	// Ensure at least one character from each category
	categories := []string{lower, upper, digits, special}
	for i, category := range categories {
		num, err := cRand.Int(cRand.Reader, big.NewInt(int64(len(category))))
		if err != nil {
			return "", err
		}
		result[i] = category[num.Int64()]
	}

	// Fill the remaining slots with random characters from all categories
	for i := len(categories); i < length; i++ {
		num, err := cRand.Int(cRand.Reader, big.NewInt(int64(len(all))))
		if err != nil {
			return "", err
		}
		result[i] = all[num.Int64()]
	}

	// Shuffle the result to ensure random distribution
	for i := range result {
		j, err := cRand.Int(cRand.Reader, big.NewInt(int64(len(result))))
		if err != nil {
			return "", err
		}
		result[i], result[j.Int64()] = result[j.Int64()], result[i]
	}

	return string(result), nil
}

// SendPasswordEmail sends an email to the user with the generated password.
func SendPasswordEmail(to string, password string) error {
	from := os.Getenv("SMTP_USERNAME")
	appPassword := os.Getenv("SMTP_PASSWORD") // App password if using Gmail with 2FA

	// Setup the SMTP server details
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")

	// Setup the message
	subject := "Subject: Your Account Password\n"
	body := fmt.Sprintf("Hello user,\n\nYour password is: %s\n\n", password)
	message := []byte(subject + body)

	// Authentication details
	auth := smtp.PlainAuth("", from, appPassword, smtpHost)

	// Sending the email
	err := smtp.SendMail(smtpHost+":"+smtpPort, auth, from, []string{to}, message)
	if err != nil {
		return err
	}

	return nil
}
