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
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"heatpump/base"
)

const (
	mqttLogPrefix = "MQTT -"
	interleave    = "Interleave"
	fast          = "Fast"
)

type Message struct{}

var mqttClient MQTT.Client

func init() {
	log.Printf("%s configuring mqtt server: %s", mqttLogPrefix, base.MqttServer)
	tlsconfig, err := NewTLSConfig()
	if err != nil {
		log.Fatalf("%s invalid TLS configuration: %v", mqttLogPrefix, err)
	}
	opts := MQTT.NewClientOptions().
		AddBroker(base.MqttServer).
		SetClientID(base.MqttClientId).
		SetConnectionLostHandler(connLostHandler).
		SetTLSConfig(tlsconfig)

	// Connection establishment and retries happen only in the dedicated MQTT
	// publisher goroutine, never in the Modbus capture goroutine.
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(10 * time.Second)
	mqttClient = MQTT.NewClient(opts)
}

// If the connection to the MQTT broker is lost, try to reconnect
func CheckConnection() {
	if !mqttClient.IsConnected() {
		mqttConnect()
	}
}

func (message *Message) Publish(topic string, retain bool, payload string) error {
	token := mqttClient.Publish(topic, 1, retain, payload)
	if !token.WaitTimeout(10 * time.Second) {
		return fmt.Errorf("MQTT publish timed out")
	}
	return token.Error()
}

func Publish(topic string, retain bool, payload string) error {
	CheckConnection()
	token := mqttClient.Publish(topic, 1, retain, payload)
	if !token.WaitTimeout(10 * time.Second) {
		return fmt.Errorf("MQTT publish timed out")
	}
	return token.Error()
}

/*** PRIVATE FUNCTIONS ***/

func mqttConnect() {
	token := mqttClient.Connect()
	if !token.WaitTimeout(10 * time.Second) {
		log.Printf("%s connection attempt timed out", mqttLogPrefix)
		return
	}
	if token.Error() != nil {
		log.Printf("%s could not get connection with broker: %v", mqttLogPrefix, token.Error())
	}
}

func connLostHandler(c MQTT.Client, err error) {
	log.Printf("%s connection to broker was lost, reason: %v", mqttLogPrefix, err)
}

func NewTLSConfig() (*tls.Config, error) {
	broker, err := url.Parse(base.MqttServer)
	if err != nil || broker.Hostname() == "" {
		return nil, fmt.Errorf("invalid MQTT broker URL %q", base.MqttServer)
	}

	// A nil RootCAs uses Go's system trust store. Certificate verification is
	// enabled by default; ServerName enforces hostname/IP SAN verification.
	config := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: broker.Hostname(),
	}

	// Optionally add a private CA while retaining the system roots.
	caFile := strings.TrimSpace(os.Getenv("MQTT_CA_FILE"))
	if caFile == "" {
		return config, nil
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("load system CA certificates: %w", err)
	}
	if roots == nil {
		return nil, fmt.Errorf("system CA certificate pool is unavailable")
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read MQTT_CA_FILE %q: %w", caFile, err)
	}
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("MQTT_CA_FILE %q contains no usable PEM certificates", caFile)
	}
	config.RootCAs = roots
	return config, nil
}
