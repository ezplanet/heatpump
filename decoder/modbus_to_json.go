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

package decoder

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"heatpump/base"
	"heatpump/domain"
	"heatpump/domain/vitocal"
	"heatpump/logger"
	"heatpump/modbus"
	"heatpump/registers"
)

const (
	OFF                        byte = 0x00
	ON                         byte = 0x01
	CRANKCASE_HEATER           byte = 0x80
	COMPRESSOR_STARTING        byte = 0x01
	COMPRESSOR_RUNNING         byte = 0x04
	COMPRESSOR_THRUST          byte = 0x08
	STATUS_STANDBY             byte = 0x02
	STATUS_COMPRESSOR_REQUIRED byte = 0x10
	STATUS_DEFROST_STARTING    byte = 0x30
	STATUS_DEFROST_ACTIVE      byte = 0x50
	VITOCAL_OFF                byte = 0x00
	VITOCAL_AUTO_COOL          byte = 0x01
	VITOCAL_AUTO_HEAT          byte = 0x02
	HEAT                       byte = 0x40
	COOL                       byte = 0x80

	VITOCAL_POWERED       = "VitocalPowered"
	VITOCAL_PUMP_ON       = "VitocalPumpOn"
	VITOCAL_STATUS_ON     = "VitocalStatusOn"
	VITOCAL_COMPRESSOR_ON = "VitocalCompressorOn"
	VITOCAL_MODE_COOL     = "VitocalModeCool"
	VITOCAL_DEFROST       = "VitocalDefrost"
)

var (
	vitocalPowered    uint8 = 0xff
	vitocalPump       uint8 = 0xff
	vitocalStatus     uint8 = 0xff
	vitocalCompressor uint8 = 0xff
	vitocalModeCool   uint8 = 0xff
	vitocalDefrost    uint8 = 0xff
)

type readRequest struct{ start, quantity uint16 }

type recorder interface {
	RecordCycle(time.Time, map[string]uint16, [][]byte, func(error)) error
	RecordHistorical(vitocal.Error, time.Time) error
}

var database recorder
var mqttEnqueue func(string, bool, string) error

// SetStore attaches an asynchronous recorder; it never performs SQLite I/O here.
func SetStore(s recorder)                                       { database = s }
func SetMQTTPublisher(enqueue func(string, bool, string) error) { mqttEnqueue = enqueue }

// Decode passively consumes the RTC/heat-pump RTU byte stream. It never writes
// to the TCP connection. TCP read boundaries are not treated as Modbus frames.
func Decode(c net.Conn) error {
	defer c.Close()
	parser := modbus.NewStreamParser(byte(base.VitocalModbusAddr))
	pendingReads := make([]readRequest, 0, 8)
	blocks := make(map[uint16]*registers.Block)
	rawRegisters := make(map[string]uint16)
	vitocal := domain.Vitocal{}
	var lastPublish time.Time
	var capture telemetryCapture
	var lastHistoricalKey string
	var machineLog, statesLog, temperaturesLog, errorsLog string
	var rawTemperatureLog string
	var cycleFrames [][]byte

	for {
		buf := make([]byte, 4096)
		_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
		n, err := c.Read(buf)
		if n > 0 {
			vitocalPowered = setVitocalStateOn(vitocalPowered, VITOCAL_POWERED)
			for _, frame := range parser.Feed(buf[:n]) {
				cycleFrames = append(cycleFrames, append([]byte(nil), frame.Raw...))
				switch frame.Function {
				case modbus.FunctionReadHoldingRegisters:
					if start, qty, ok := frame.ReadRequest(); ok {
						pendingReads = append(pendingReads, readRequest{start, qty})
						logger.Log.Trace().Msgf("FC03 request start=%d quantity=%d", start, qty)
						continue
					}
					if !frame.IsReadResponse() {
						continue
					}
					qty := uint16(frame.Data[0] / 2)
					start, found := takeReadRequest(&pendingReads, qty)
					if !found {
						logger.Log.Debug().Msgf("FC03 response (%d registers) has no matching request; retaining frame only: %s", qty, frame)
						continue
					}
					block, blockErr := registers.FromRead(start, frame, time.Now())
					if blockErr != nil {
						logger.Log.Warn().Err(blockErr).Msg("cannot decode register block")
						continue
					}
					blocks[start] = block
					mergeBlock(rawRegisters, block)
					if start == 980 && qty == 5 {
						if event, ok := decodeHistoricalError(block.Values); ok {
							key := fmt.Sprintf("%d/%d/%d", event.Index, event.Code, event.TimestampUTC.Unix())
							if key != lastHistoricalKey {
								capture.noteHistorical()
								lastHistoricalKey = key
							}
							if database != nil {
								if err := database.RecordHistorical(event, time.Now()); err != nil {
									logger.Log.Error().Err(err).Msg("persist historical error")
								}
							}
							vitocal.Errors.Historical = &event
							logger.Log.Info().Msgf("historical error: index=%d code=%d timestamp=%s unknown_1=%d",
								event.Index, event.Code, event.TimestampUTC.Format(time.RFC3339), *event.Unknown1)
						}
					}
					switch start {
					case 399:
						decodeTemperatures(&vitocal, block)
						temperaturesLog, rawTemperatureLog = temperatureLog(&vitocal, block)
					case 7214:
						decodeStates(&vitocal, block)
						statesLog = stateLog(block)
					case 480:
						decodeMachine(&vitocal, block)
						machineLog = machineLogText(block)
					case 970:
						decodeErrors(&vitocal, block)
						errorsLog = errorLog(block)
					default:
						logger.Log.Trace().Msgf("decoded additional FC03 block start=%d count=%d", block.Start, block.Count)
					}
					if haveCompleteCycle(blocks) {
						vitocal.Timestamp = time.Now()
						if database != nil && capture.shouldRecord(&vitocal, rawRegisters, vitocal.Timestamp) {
							historicalGeneration := capture.beginWrite()
							snapshot := cloneTelemetry(vitocal)
							rawSnapshot := make(map[string]uint16, len(rawRegisters))
							for address, value := range rawRegisters {
								rawSnapshot[address] = value
							}
							at := vitocal.Timestamp
							if err := database.RecordCycle(at, rawRegisters, cycleFrames, func(writeErr error) {
								if writeErr != nil {
									capture.recordFailed()
									logger.Log.Error().Err(writeErr).Msg("SQLite telemetry cycle failed after retries")
									return
								}
								capture.markRecorded(&snapshot, rawSnapshot, at, historicalGeneration)
							}); err != nil {
								capture.recordFailed()
								logger.Log.Error().Err(err).Msg("enqueue telemetry cycle for SQLite")
							}
						}
						if publishTelemetry(&vitocal, &lastPublish, machineLog, statesLog, temperaturesLog, errorsLog, rawTemperatureLog) {
							// Clear only after the immutable payload has been accepted by the
							// independent MQTT queue; the publisher owns broker retries.
							vitocal.Errors.Historical = nil
						}
						// The next set of four polling responses forms the next telemetry cycle.
						blocks = make(map[uint16]*registers.Block)
						cycleFrames = nil
						rawRegisters = make(map[string]uint16)
					}
				case modbus.FunctionWriteSingleRegister, modbus.FunctionWriteMultipleRegister:
					if start, values, ok := frame.Write(); ok {
						for i, value := range values {
							logger.Log.Debug().Msgf("observed Modbus write FC%02X register=%d value=%d (0x%04X)", frame.Function, int(start)+i, value, value)
						}
					} else {
						logger.Log.Trace().Msgf("observed write frame: %s", frame)
					}
				}
			}
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if vitocalPowered != OFF {
					removeStateFiles()
					vitocalPowered, vitocalStatus, vitocalCompressor, vitocalPump, vitocalModeCool, vitocalDefrost = OFF, OFF, OFF, OFF, OFF, OFF
				}
				continue
			}
			if err == io.EOF {
				return io.EOF
			}
			return fmt.Errorf("reading Modbus TCP stream: %w", err)
		}
	}
}

func takeReadRequest(queue *[]readRequest, quantity uint16) (uint16, bool) {
	// Modbus RTU is request/response serial here: correlate strictly with the
	// oldest outstanding request. Never infer a register address from length.
	if len(*queue) == 0 || (*queue)[0].quantity != quantity {
		return 0, false
	}
	request := (*queue)[0]
	*queue = (*queue)[1:]
	return request.start, true
}

func haveCompleteCycle(blocks map[uint16]*registers.Block) bool {
	return blocks[399] != nil && blocks[7214] != nil && blocks[480] != nil && blocks[970] != nil
}

func mergeBlock(rawRegisters map[string]uint16, block *registers.Block) {
	for address, raw := range block.RawMap() {
		rawRegisters[address] = raw
	}
}

func register(block *registers.Block, address uint16) (uint16, bool) { return block.Get(address) }
func scaledSigned(block *registers.Block, address uint16) (float64, bool) {
	raw, ok := register(block, address)
	return float64(int16(raw)) / 10, ok
}

func decodeTemperatures(v *domain.Vitocal, b *registers.Block) {
	if n, ok := scaledSigned(b, 400); ok {
		v.Temperatures.WaterIn = fmt.Sprintf("%.1f", n)
	}
	if n, ok := scaledSigned(b, 401); ok {
		v.Temperatures.WaterOut = fmt.Sprintf("%.1f", n)
	}
	if n, ok := scaledSigned(b, 405); ok {
		v.Temperatures.DomesticHotWater = fmt.Sprintf("%.1f", n)
	}
	if n, ok := scaledSigned(b, 428); ok {
		v.Temperatures.External = fmt.Sprintf("%.1f", n)
	}
	if n, ok := scaledSigned(b, 422); ok {
		v.Temperatures.CompressorIn = fmt.Sprintf("%.1f", n)
	}
	if n, ok := scaledSigned(b, 433); ok {
		v.Temperatures.CompressorOut = fmt.Sprintf("%.1f", n)
	}
	if raw, ok := register(b, 406); ok {
		v.PressureCondensation = int(raw)
	}
	if raw, ok := register(b, 414); ok {
		v.PressureSuction = int(raw)
	}
}

func decodeStates(v *domain.Vitocal, b *registers.Block) {
	word0, _ := register(b, 7214)
	word2, _ := register(b, 7216)
	first, second := byte(word0>>8), byte(word0)
	if first&STATUS_STANDBY == 0 {
		v.Status = domain.ON
		vitocalStatus = setVitocalStateOn(vitocalStatus, VITOCAL_STATUS_ON)
	} else {
		v.Status = domain.OFF
		vitocalStatus = setVitocalStateOff(vitocalStatus, VITOCAL_STATUS_ON)
	}
	if first&STATUS_COMPRESSOR_REQUIRED == STATUS_COMPRESSOR_REQUIRED {
		v.CompressorRequired = true
		vitocalCompressor = setVitocalStateOn(vitocalCompressor, VITOCAL_COMPRESSOR_ON)
	} else {
		v.CompressorRequired = false
		vitocalCompressor = setVitocalStateOff(vitocalCompressor, VITOCAL_COMPRESSOR_ON)
	}
	if first&STATUS_DEFROST_STARTING == STATUS_DEFROST_STARTING {
		v.Defrost = domain.DEFROST_STARTING
		vitocalDefrost = setVitocalStateOn(vitocalDefrost, VITOCAL_DEFROST)
	} else if first&STATUS_DEFROST_ACTIVE == STATUS_DEFROST_ACTIVE {
		v.Defrost = domain.DEFROST_ACTIVE
		vitocalDefrost = setVitocalStateOn(vitocalDefrost, VITOCAL_DEFROST)
	} else {
		v.Defrost = domain.DEFROST_INACTIVE
		vitocalDefrost = setVitocalStateOff(vitocalDefrost, VITOCAL_DEFROST)
	}
	switch second {
	case VITOCAL_OFF:
		v.ControlMode = domain.CONTROL_MODE_OFF
	case VITOCAL_AUTO_COOL:
		v.ControlMode = domain.CONTROL_MODE_COOL
	case VITOCAL_AUTO_HEAT:
		v.ControlMode = domain.CONTROL_MODE_HEAT
	}
	modeByte := byte(word2 >> 8)
	switch modeByte {
	case HEAT:
		v.Mode = domain.MODE_HEAT
		vitocalModeCool = setVitocalStateOff(vitocalModeCool, VITOCAL_MODE_COOL)
	case COOL:
		v.Mode = domain.MODE_COOL
		vitocalModeCool = setVitocalStateOn(vitocalModeCool, VITOCAL_MODE_COOL)
	}
	// Compatibility contract: compressor_hz stays an integer raw value (e.g. 462).
	// Existing consumers divide this value by 10 to obtain Hz.
	if raw, ok := register(b, 7219); ok {
		v.CompressorHz = int(raw)
	}
	if raw, ok := register(b, 7220); ok {
		v.FanSpeed = int(raw)
	}
	if raw, ok := register(b, 7221); ok {
		v.PumpSpeed = int(raw)
	}
	if raw, ok := register(b, 7222); ok {
		v.Hours = int(raw)
	}
}

func decodeMachine(v *domain.Vitocal, b *registers.Block) {
	w0, _ := register(b, 480)
	w2, _ := register(b, 482)
	b3, b4 := byte(w0>>8), byte(w0)
	if b3&ON == 0 {
		if v.CompressorRequired {
			if b4&COMPRESSOR_STARTING == COMPRESSOR_STARTING {
				v.CompressorStatus = domain.STARTING2
			} else {
				v.CompressorStatus = domain.STARTING
			}
		} else {
			v.CompressorStatus = domain.OFF
		}
	} else if b3&OFF == 0 {
		v.CompressorStatus = domain.ON
	}
	if b3&CRANKCASE_HEATER == CRANKCASE_HEATER {
		v.CrankcaseHeater = domain.ON
	} else {
		v.CrankcaseHeater = domain.OFF
	}
	if b4&COMPRESSOR_THRUST == COMPRESSOR_THRUST {
		v.CompressorThrust = domain.ON
	} else {
		v.CompressorThrust = domain.OFF
	}
	if w2&0x0600 == 0x0600 {
		v.PumpStatus = domain.ON
		vitocalPump = setVitocalStateOn(vitocalPump, VITOCAL_PUMP_ON)
	} else if w2&0x0200 == 0x0200 {
		v.PumpStatus = domain.WATER_PUMP_VENTING
		vitocalPump = setVitocalStateOn(vitocalPump, VITOCAL_PUMP_ON)
	} else {
		v.PumpStatus = domain.OFF
		vitocalPump = setVitocalStateOff(vitocalPump, VITOCAL_PUMP_ON)
	}
}

func decodeErrors(v *domain.Vitocal, b *registers.Block) {
	v.Errors.Active = nil
	for slot := uint16(0); slot < 5; slot++ {
		code, ok := register(b, 970+slot)
		if !ok || code == 0 {
			continue
		}
		if v.Errors.Active != nil {
			logger.Log.Warn().Msg("multiple active-error registers are non-zero; MQTT Error.Active represents the first occupied slot")
			continue
		}
		v.Errors.Active = &vitocal.Error{Index: slot + 1, Code: code, TimestampUTC: b.Timestamp.UTC()}
	}
}

func temperatureLog(v *domain.Vitocal, b *registers.Block) (string, string) {
	var high, low float64
	if n, ok := scaledSigned(b, 401); ok {
		high = n
	}
	if n, ok := scaledSigned(b, 400); ok {
		low = n
	}
	out := fmt.Sprintf("Temp: wtr_in=%.1f wtr_out=%.1f domestic_hot_water=%s ext=%s cmp_in=%s cmp_out=%s - Press: suct=%.2f cond=%.2f", low, high, v.Temperatures.DomesticHotWater, v.Temperatures.External, v.Temperatures.CompressorIn, v.Temperatures.CompressorOut, float64(v.PressureSuction)/100, float64(v.PressureCondensation)/100)
	raw := ""
	for i, x := range b.Values {
		raw += fmt.Sprintf("%04x ", x)
		if i >= 49 {
			break
		}
	}
	return out, raw
}
func stateLog(b *registers.Block) string {
	s := ""
	for _, v := range b.Values {
		s += fmt.Sprintf(" %04x", v)
	}
	return s
}
func machineLogText(b *registers.Block) string {
	s := ""
	for _, v := range b.Values {
		s += fmt.Sprintf(" %04x", v)
	}
	return s
}
func errorLog(b *registers.Block) string {
	s := ""
	for _, v := range b.Values {
		s += fmt.Sprintf(" %d", v)
	}
	return s
}

// decodeHistoricalError interprets the five-word record at register 980.
// Word 0 is unknown_1; words 1 and 2 are index and code; words 3-4
// form a high-word-first unsigned Unix timestamp.
func decodeHistoricalError(values []uint16) (vitocal.Error, bool) {
	if len(values) != 5 {
		return vitocal.Error{}, false
	}
	unknown1 := values[0]
	unixTimestamp := uint32(values[3])<<16 | uint32(values[4])
	return vitocal.Error{
		Unknown1:     &unknown1,
		Index:        values[1],
		Code:         values[2],
		TimestampUTC: time.Unix(int64(unixTimestamp), 0).UTC(),
	}, true
}

func publishTelemetry(v *domain.Vitocal, last *time.Time, machine, states, temperatures, errors, raw string) bool {
	payload, err := json.Marshal(v)
	if err != nil {
		logger.Log.Error().Err(err).Msg("failed to generate telemetry JSON")
		return false
	}
	seconds := telemetryThrottleSeconds(v)
	if v.Timestamp.Sub(*last).Seconds() < seconds {
		return false
	}
	logger.Log.Info().Msgf("%s - %s - %s - %s", machine, states, temperatures, errors)

	if mqttEnqueue == nil {
		logger.Log.Error().Msg("MQTT publisher is not configured")
		return false
	}
	if err := mqttEnqueue(base.MqttTopic, false, string(payload)); err != nil {
		logger.Log.Error().Err(err).Msg("error sending telemetry to MQTT")
		return false
	}
	*last = v.Timestamp
	return true
}

func setVitocalStateOn(state uint8, file string) uint8 {
	if state == OFF || state == 0xff {
		if _, err := os.Create(base.BaseSHM + file); err != nil {
			logger.Log.Error().Err(err).Msgf("creating state file %s", file)
			return state
		}
		return ON
	}
	return state
}
func setVitocalStateOff(state uint8, file string) uint8 {
	if state == ON || state == 0xff {
		if err := os.Remove(base.BaseSHM + file); err != nil && !os.IsNotExist(err) {
			logger.Log.Error().Err(err).Msgf("removing state file %s", file)
			return state
		}
		return OFF
	}
	return state
}
func removeStateFiles() {
	for _, name := range []string{VITOCAL_POWERED, VITOCAL_STATUS_ON, VITOCAL_PUMP_ON, VITOCAL_COMPRESSOR_ON, VITOCAL_MODE_COOL, VITOCAL_DEFROST} {
		_ = os.Remove(base.BaseSHM + name)
	}
}

// ParseRawRegisterAddress is exported for diagnostic tools consuming register keys.
func ParseRawRegisterAddress(s string) (uint16, error) {
	n, err := strconv.ParseUint(s, 10, 16)
	return uint16(n), err
}
