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

package registers

// DataType describes how a raw 16-bit register is interpreted.
type DataType string

const (
	Unsigned16 DataType = "uint16"
	Signed16   DataType = "int16"
	Bitfield16 DataType = "bitfield16"
)

type Definition struct {
	Address     uint16   `json:"address"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	DataType    DataType `json:"data_type"`
	Scale       float64  `json:"scale"`
	Unit        string   `json:"unit,omitempty"`
	Confidence  int      `json:"confidence"`
	Source      string   `json:"source"`
	Offset      float64  `json:"offset"`
}

// Catalogue contains only registers for which the project has a documented or
// previously established interpretation. Unknown words remain available raw.
var Catalogue = map[uint16]Definition{
	253:  {253, "evaporation_temperature", "Evaporator temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	254:  {254, "condensation_temperature", "Condenser temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	305:  {305, "compressor_operating_hours", "Compressor operating hours", Unsigned16, 1, "h", 4, "Viessmann controller Modbus table 6192677-02; width/rollover not independently verified", 0},
	7000: {7000, "fan_output", "Fan output", Unsigned16, 0.1, "%", 5, "Viessmann controller Modbus table 6192677-02", 0},
	7001: {7001, "circulation_pump_output", "Circulation pump output", Unsigned16, 0.1, "%", 5, "Viessmann controller Modbus table 6192677-02", 0},
	950:  {950, "alarm_bitmap_1", "Alarm bitmap 1", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	951:  {951, "alarm_bitmap_2", "Alarm bitmap 2", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	952:  {952, "alarm_bitmap_3", "Alarm bitmap 3", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	953:  {953, "alarm_bitmap_4", "Alarm bitmap 4", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	954:  {954, "alarm_bitmap_5", "Alarm bitmap 5", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	955:  {955, "alarm_bitmap_6", "Alarm bitmap 6", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	956:  {956, "alarm_bitmap_7", "Alarm bitmap 7", Bitfield16, 1, "", 5, "Viessmann controller Modbus table 6192677-02", 0},
	1002: {1002, "heating_setpoint", "Heating water setpoint", Signed16, 0.1, "°C", 4, "Observed RTC writes and readback behaviour; empirically verified", 0},
	400:  {400, "water_inlet_temperature", "Heating water inlet temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	401:  {401, "water_outlet_temperature", "Heating water outlet temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	405:  {405, "dhw_temperature", "Domestic hot water temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	406:  {406, "condensation_pressure", "High-side / condensation pressure", Unsigned16, 0.01, "bar", 5, "Viessmann controller Modbus table 6192677-02", 0},
	414:  {414, "suction_pressure", "Low-side / suction pressure", Unsigned16, 0.01, "bar", 5, "Viessmann controller Modbus table 6192677-02", 0},
	422:  {422, "compressor_suction_temperature", "Compressor suction temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	428:  {428, "outdoor_temperature", "Outdoor air temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	433:  {433, "compressor_1_discharge_temperature", "Compressor 1 discharge temperature", Signed16, 0.1, "°C", 5, "Viessmann controller Modbus table 6192677-02", 0},
	434:  {434, "compressor_2_discharge_temperature", "Compressor 2 discharge temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	435:  {435, "compressor_3_discharge_temperature", "Compressor 3 discharge temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	437:  {437, "solar_collector_temperature", "Solar collector temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	438:  {438, "solar_storage_temperature", "Solar energy storage temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	440:  {440, "remote_system_temperature", "Remote system temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	443:  {443, "heating_mixer_supply_temperature", "Heating panel mixer supply temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	444:  {444, "flow_rate", "Flow rate (manual gives range 0–800; unit not specified)", Unsigned16, 1, "", 3, "Viessmann controller Modbus table 6192677-02; unit unresolved", 0},
	447:  {447, "dhw_recirculation_temperature", "DHW recirculation temperature", Signed16, 0.1, "°C", 4, "Viessmann controller Modbus table 6192677-02", 0},
	7214: {7214, "machine_status_word_1", "Machine/status word; bit interpretation retained in legacy state decoder", Bitfield16, 1, "", 3, "Observed RTC register block; partial bit meanings in RECORDS.md", 0},
	7215: {7215, "machine_status_word_2", "Machine/status word; bit interpretation retained in legacy state decoder", Bitfield16, 1, "", 3, "Observed RTC register block; partial bit meanings in RECORDS.md", 0},
	7216: {7216, "machine_status_word_3", "Machine/status word; bit interpretation retained in legacy state decoder", Bitfield16, 1, "", 3, "Observed RTC register block; partial bit meanings in RECORDS.md", 0},
	7219: {7219, "compressor_frequency", "Compressor frequency in tenths of Hz", Unsigned16, 0.1, "Hz", 4, "Observed values and field mapping in project decoder; JSON remains raw integer", 0},
	7220: {7220, "fan_output_raw", "Fan output raw value; unit/scale not confirmed", Unsigned16, 1, "", 2, "Observed field position; unit unresolved", 0},
	7221: {7221, "circulation_pump_output_raw", "Circulation pump output raw value; unit/scale not confirmed", Unsigned16, 1, "", 2, "Observed field position; unit unresolved", 0},
	7222: {7222, "operating_hours_raw", "Operating hours counter as exposed by the RTC block", Unsigned16, 1, "h", 3, "Observed field position; counter width/rollover not verified", 0},
	480:  {480, "machine_status", "Machine status word", Bitfield16, 1, "", 3, "Observed RTC register block; bit meanings in RECORDS.md", 0},
	481:  {481, "machine_status_detail", "Machine status detail word", Bitfield16, 1, "", 3, "Observed RTC register block; bit meanings in RECORDS.md", 0},
	482:  {482, "machine_status_flags", "Machine status flags", Bitfield16, 1, "", 3, "Observed RTC register block; bit meanings in RECORDS.md", 0},
	970:  {970, "error_1", "Current error word 1", Unsigned16, 1, "", 4, "Observed error block and project decoder", 0},
	971:  {971, "error_2", "Current error word 2", Unsigned16, 1, "", 4, "Observed error block and project decoder", 0},
	972:  {972, "error_3", "Current error word 3", Unsigned16, 1, "", 4, "Observed error block and project decoder", 0},
	973:  {973, "error_4", "Current error word 4", Unsigned16, 1, "", 4, "Observed error block and project decoder", 0},
	974:  {974, "error_5", "Current error word 5", Unsigned16, 1, "", 4, "Observed error block and project decoder", 0},
}
