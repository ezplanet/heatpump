//BSD 2-Clause License
//
//Copyright (c) 2023, Mauro Mozzarelli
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

package base

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	environmentKey     string = "ENVIRONMENT"
	environmentDefault string = "e0"

	loglevelKey     string = "LOG_LEVEL"
	logLevelDefault string = "info"

	logFileKey     string = "LOG_FILE"
	logFileDefault string = "stderr"

	mqttServerKey     string = "MQTT_SERVER"
	mqttServerDefault string = "ssl://lambo.ezplanet.org:8883"

	mqttClientIdKey     string = "MQTT_CLIENT_ID"
	mqttClientIdDefault string = "heatpump"

	mqttTopicKey     string = "MQTT_TOPIC"
	mqttTopicDefault string = "climatico/vitocal"

	vitocalModbusAddrKey     string = "MODBUS_ADDR"
	vitocalModbusAddrDefault int    = 1

	vitocalModbusTcpKey     string = "MODBUS_TCP"
	vitocalModbusTcpDefault string = "heatpump:502"

	modbusConnectionTimeoutMinutesKey     string = "MODBUS_CONNECTION_TIMEOUT_MINUTES"
	modbusConnectionTimeoutMinutesDefault int    = 60

	standbyThrottleSecondsKey     string = "STANDBY_THROTTLE_SECONDS"
	standbyThrottleSecondsDefault int    = 60

	runningThrottleSecondsKey     string = "RUNNING_THROTTLE_SECONDS"
	runningThrottleSecondsDefault int    = 1

	baseSHMKey     string = "BASE_SHM"
	baseSHMDefault string = "/dev/shm"

	rawLogKey     string = "RAWLOG"
	rawLogDefault bool   = false

	fullRawRetentionDaysKey            string = "FULL_RAW_HISTORY_RETENTION_DAYS"
	fullRawRetentionDaysDefault        int    = 30
	olderRunningIntervalMinutesKey     string = "OLDER_RUNNING_INTERVAL_MINUTES"
	olderRunningIntervalMinutesDefault int    = 5
	olderIdleIntervalMinutesKey        string = "OLDER_IDLE_INTERVAL_MINUTES"
	olderIdleIntervalMinutesDefault    int    = 15
)

var (
	Environment                    string
	LogLevel                       string
	LogFile                        string
	MqttServer                     string
	MqttClientId                   string
	MqttTopic                      string
	VitocalModbusAddr              int
	VitocalModbusTcp               string
	ModbusConnectionTimeoutMinutes int
	StandbyThrottleSeconds         float64
	RunningThrottleSeconds         float64
	BaseSHM                        string
	RawLog                         bool
	FullRawHistoryRetentionDays    int
	OlderRunningIntervalMinutes    int
	OlderIdleIntervalMinutes       int
)

func init() {
	var err error

	err = godotenv.Load() //Load .env file
	if err != nil {
		log.Print(err)
	}

	Environment = os.Getenv(environmentKey)
	if len(Environment) <= 0 {
		Environment = environmentDefault
	}

	LogLevel = strings.ToLower(os.Getenv(loglevelKey))
	if len(LogLevel) <= 0 {
		LogLevel = logLevelDefault
	}

	LogFile = logOutputOrDefault(os.Getenv(logFileKey), logFileDefault)

	MqttServer = os.Getenv(mqttServerKey)
	if len(MqttServer) <= 0 {
		MqttServer = mqttServerDefault
	}

	MqttClientId = stringOrDefault(os.Getenv(mqttClientIdKey), mqttClientIdDefault)
	MqttTopic = stringOrDefault(os.Getenv(mqttTopicKey), mqttTopicDefault)

	if len(os.Getenv(vitocalModbusAddrKey)) == 0 {
		VitocalModbusAddr = vitocalModbusAddrDefault
	} else {
		VitocalModbusAddr, err = strconv.Atoi(os.Getenv(vitocalModbusAddrKey))
		if err != nil {
			VitocalModbusAddr = vitocalModbusAddrDefault
		}
	}

	VitocalModbusTcp = os.Getenv(vitocalModbusTcpKey)
	if len(VitocalModbusTcp) <= 0 {
		VitocalModbusTcp = vitocalModbusTcpDefault
	}

	if len(os.Getenv(modbusConnectionTimeoutMinutesKey)) == 0 {
		ModbusConnectionTimeoutMinutes = modbusConnectionTimeoutMinutesDefault
	} else {
		ModbusConnectionTimeoutMinutes, err = strconv.Atoi(os.Getenv(modbusConnectionTimeoutMinutesKey))
		if err != nil {
			ModbusConnectionTimeoutMinutes = modbusConnectionTimeoutMinutesDefault
		}
	}

	if len(os.Getenv(standbyThrottleSecondsKey)) == 0 {
		StandbyThrottleSeconds = float64(standbyThrottleSecondsDefault)
	} else {
		StandbyThrottleSecondsInt, err := strconv.Atoi(os.Getenv(standbyThrottleSecondsKey))
		if err != nil {
			StandbyThrottleSeconds = float64(standbyThrottleSecondsDefault)
		} else {
			StandbyThrottleSeconds = float64(StandbyThrottleSecondsInt)
		}
	}

	if len(os.Getenv(runningThrottleSecondsKey)) == 0 {
		RunningThrottleSeconds = float64(runningThrottleSecondsDefault)
	} else {
		RunningThrottleSecondsInt, err := strconv.Atoi(os.Getenv(runningThrottleSecondsKey))
		if err != nil {
			RunningThrottleSeconds = float64(runningThrottleSecondsDefault)
		} else {
			RunningThrottleSeconds = float64(RunningThrottleSecondsInt)
		}
	}

	BaseSHM = os.Getenv(baseSHMKey)
	if len(BaseSHM) <= 0 {
		BaseSHM = baseSHMDefault
	} else {
		err := os.MkdirAll(BaseSHM, 0755)
		if err != nil {
			BaseSHM = baseSHMDefault
		}
	}
	if BaseSHM[len(BaseSHM)-1:] != "/" {
		BaseSHM = BaseSHM + "/"
	}

	if len(os.Getenv(rawLogKey)) == 0 {
		RawLog = rawLogDefault
	} else {
		RawLog, err = strconv.ParseBool(os.Getenv(rawLogKey))
		if err != nil {
			RawLog = rawLogDefault
		}
	}
	FullRawHistoryRetentionDays = positiveIntEnv(fullRawRetentionDaysKey, fullRawRetentionDaysDefault)
	OlderRunningIntervalMinutes = positiveIntEnv(olderRunningIntervalMinutesKey, olderRunningIntervalMinutesDefault)
	OlderIdleIntervalMinutes = positiveIntEnv(olderIdleIntervalMinutesKey, olderIdleIntervalMinutesDefault)

	log.Print("RAWLOG: ", RawLog)
}

func positiveIntEnv(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		log.Printf("invalid %s=%q; using default %d", key, value, fallback)
		return fallback
	}
	return n
}

// stringOrDefault applies a fallback to an unset or empty string setting.
func stringOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// logOutputOrDefault normalises stdout/stderr but preserves path case because
// file names may be case-sensitive on the target filesystem.
func logOutputOrDefault(value, fallback string) string {
	value = stringOrDefault(value, fallback)
	if strings.EqualFold(value, "stdout") || strings.EqualFold(value, "stderr") {
		return strings.ToLower(value)
	}
	return value
}
