package mqtt

import (
	"testing"

	"heatpump/base"
)

func TestNewTLSConfigVerifiesBrokerIdentity(t *testing.T) {
	original := base.MqttServer
	base.MqttServer = "ssl://broker.example.test:8883"
	t.Cleanup(func() { base.MqttServer = original })

	t.Setenv("MQTT_CA_FILE", "")
	cfg, err := NewTLSConfig()
	if err != nil {
		t.Fatalf("NewTLSConfig() error = %v", err)
	}
	if cfg.InsecureSkipVerify {
		t.Fatal("TLS certificate verification must remain enabled")
	}
	if cfg.ServerName != "broker.example.test" {
		t.Fatalf("ServerName = %q, want broker.example.test", cfg.ServerName)
	}
	if cfg.MinVersion < 0x0303 { // TLS 1.2
		t.Fatalf("MinVersion = %#x, want at least TLS 1.2", cfg.MinVersion)
	}
	if cfg.RootCAs != nil {
		t.Fatal("without MQTT_CA_FILE, RootCAs should use the system trust store")
	}
}

func TestNewTLSConfigRejectsInvalidBrokerURL(t *testing.T) {
	original := base.MqttServer
	base.MqttServer = "not-a-broker-url"
	t.Cleanup(func() { base.MqttServer = original })
	t.Setenv("MQTT_CA_FILE", "")
	if _, err := NewTLSConfig(); err == nil {
		t.Fatal("NewTLSConfig() expected an error for a broker URL without a hostname")
	}
}

func TestNewTLSConfigRejectsUnreadableCustomCA(t *testing.T) {
	original := base.MqttServer
	base.MqttServer = "ssl://broker.example.test:8883"
	t.Cleanup(func() { base.MqttServer = original })

	t.Setenv("MQTT_CA_FILE", t.TempDir()+"/missing-ca.pem")
	if _, err := NewTLSConfig(); err == nil {
		t.Fatal("NewTLSConfig() expected an error for an unreadable MQTT_CA_FILE")
	}
}
