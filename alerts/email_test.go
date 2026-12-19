package alerts

import "testing"

func TestSMTPAuthenticationIsOptional(t *testing.T) {
	c := Config{Host: "smtp.lan", Port: "25", From: "heatpump@example.org", To: "ops@example.org", TLS: "none"}
	if err := c.Validate(); err != nil {
		t.Fatalf("unauthenticated LAN relay should be valid: %v", err)
	}
	c.Username = "heatpump"
	if err := c.Validate(); err == nil {
		t.Fatal("username without password must be rejected")
	}
	c.Password = "secret"
	if err := c.Validate(); err != nil {
		t.Fatalf("username/password pair should be valid: %v", err)
	}
}
