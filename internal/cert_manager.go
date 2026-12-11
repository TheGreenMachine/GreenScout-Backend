package internal

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GetCertificate returns the user's certificate, generating a new one if missing or invalid.
func GetCertificate(username, role string) (string, error) {
	var cert sql.NullString
	err := userDB.QueryRow("SELECT certificate FROM users WHERE username = ?", username).Scan(&cert)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("unknown user %q", username)
	}
	if err != nil {
		return "", fmt.Errorf("looking up certificate for %q: %w", username, err)
	}

	if cert.Valid && cert.String != "" {
		if _, ok := VerifyCertificate(cert.String); ok {
			return cert.String, nil
		}
	}

	newCert, err := newToken()
	if err != nil {
		return "", fmt.Errorf("generating certificate: %w", err)
	}
	if _, err := authDB.Exec("INSERT INTO certs VALUES (?, ?, ?)", newCert, role, username); err != nil {
		return "", fmt.Errorf("inserting cert for %q: %w", username, err)
	}
	if _, err := userDB.Exec("UPDATE users SET certificate = ? WHERE username = ?", newCert, username); err != nil {
		return "", fmt.Errorf("updating cert for %q: %w", username, err)
	}
	return newCert, nil
}

// VerifyCertificate returns the role for a certificate, or false if it isn't valid.
func VerifyCertificate(certificate string) (string, bool) {
	if certificate == "" {
		return "none", false
	}
	var role string
	err := authDB.QueryRow("SELECT role FROM certs WHERE certificate = ?", certificate).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "none", false // not found: normal, don't log
	}
	if err != nil {
		LogError(err, "error verifying certificate")
		return "none", false
	}
	return role, true
}
