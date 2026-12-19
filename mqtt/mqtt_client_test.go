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
