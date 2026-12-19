//BSD 2-Clause License
//
//Copyright (c) 2026, Mauro Mozzarelli
//
//Redistribution and use in source and binary forms, with or without
//modification, are permitted provided that the following conditions are met:
//
//1. Redistributions of source code must retain the above copyright notice, this
//list of conditions and the following disclaimer.
//
//2. Redistributions in binary form must reproduce the above copyright notice,
//this list of conditions and the following disclaimer in the documentation
//and/or other materials provided with the distribution.
//
//THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
//AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
//IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
//DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
//FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
//DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
//SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
//CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
//OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
//OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

package alerts

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"

	"heatpump/logger"
	"heatpump/storage"
)

type Config struct{ Host, Port, From, To, Username, Password, TLS string }

func ConfigFromEnv() Config {
	return Config{Host: os.Getenv("SMTP_HOST"), Port: env("SMTP_PORT", "25"), From: os.Getenv("SMTP_FROM"), To: os.Getenv("SMTP_TO"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"), TLS: strings.ToLower(env("SMTP_TLS", "none"))}
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func (c Config) Enabled() bool { return c.Host != "" && c.From != "" && c.To != "" }
func (c Config) Validate() error {
	if !c.Enabled() {
		return nil
	}
	if (c.Username == "") != (c.Password == "") {
		return fmt.Errorf("SMTP_USERNAME and SMTP_PASSWORD must either both be set or both be empty")
	}
	if c.TLS != "none" && c.TLS != "starttls" && c.TLS != "tls" {
		return fmt.Errorf("SMTP_TLS must be none, starttls or tls")
	}
	return nil
}
func (c Config) Send(subject, body string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !c.Enabled() {
		return fmt.Errorf("SMTP alerts configured incompletely: SMTP_HOST, SMTP_FROM and SMTP_TO are required")
	}
	addr := net.JoinHostPort(c.Host, c.Port)
	msg := []byte("From: " + c.From + "\r\nTo: " + c.To + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body + "\r\n")
	var auth smtp.Auth
	if c.Username != "" {
		auth = smtp.PlainAuth("", c.Username, c.Password, c.Host)
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if c.TLS == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if c.TLS == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server does not advertise STARTTLS")
		}
		if err = client.StartTLS(&tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(c.From); err != nil {
		return err
	}
	if err = client.Rcpt(c.To); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// RunOutbox polls the durable outbox. Failed deliveries remain pending and are
// retried after a delay; notification creation is committed with the error edge.
func RunOutbox(store *storage.Store, cfg Config, stop <-chan struct{}) {
	if !cfg.Enabled() {
		logger.Log.Warn().Msg("SMTP alerting disabled: configure SMTP_HOST, SMTP_FROM and SMTP_TO")
		return
	}
	if err := cfg.Validate(); err != nil {
		logger.Log.Error().Err(err).Msg("invalid SMTP configuration")
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			pending, err := store.PendingNotifications(20)
			if err != nil {
				logger.Log.Error().Err(err).Msg("read SMTP notification outbox")
				continue
			}
			for _, n := range pending {
				subject := "Vitocal active error"
				verb := "ACTIVE"
				if n.Type == "cleared" {
					subject = "Vitocal error cleared"
					verb = "CLEARED"
				}
				body := fmt.Sprintf("Heat pump error %s\nSlot: %d\nError code: %d\nTransition timestamp (UTC): %s\nNotification ID: %d\n", verb, n.Slot, n.Code, n.Timestamp, n.ID)
				if err := cfg.Send(subject, body); err != nil {
					logger.Log.Error().Err(err).Msgf("send SMTP notification %d", n.ID)
					_ = store.MarkNotificationFailed(n.ID, err)
					time.Sleep(time.Second)
					continue
				}
				if err := store.MarkNotificationSent(n.ID); err != nil {
					logger.Log.Error().Err(err).Msgf("mark SMTP notification %d sent", n.ID)
				}
			}
		}
	}
}
