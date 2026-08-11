package main

import (
	"fmt"
	"log"
	"net/smtp"
)

// sendEmail delivers via the admin-configured SMTP server. If SMTP hasn't
// been configured yet, it falls back to logging the message so the flow
// (and its links) can still be exercised locally without a real mailbox.
func sendEmail(config SMTPConfig, to, subject, body string) error {
	if !config.isReady() {
		log.Printf("SMTP not configured - would send email to %s:\nSubject: %s\n%s", to, subject, body)
		return nil
	}

	addr := fmt.Sprintf("%s:%d", config.Host, config.Port)
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s\r\n", config.FromAddress, to, subject, body)

	var auth smtp.Auth
	if config.Username != "" {
		auth = smtp.PlainAuth("", config.Username, config.Password, config.Host)
	}

	return smtp.SendMail(addr, auth, config.FromAddress, []string{to}, []byte(message))
}
