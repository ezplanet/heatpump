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

package modbus

import (
	"encoding/binary"
	"fmt"
)

const (
	FunctionReadHoldingRegisters  byte = 0x03
	FunctionWriteSingleRegister   byte = 0x06
	FunctionWriteMultipleRegister byte = 0x10
)

// Frame is one CRC-validated Modbus RTU frame reconstructed from the TCP byte stream.
// Data excludes the slave, function and CRC bytes.
type Frame struct {
	Slave    byte
	Function byte
	Data     []byte
	Raw      []byte
}

func (f Frame) IsReadRequest() bool {
	return f.Function == FunctionReadHoldingRegisters && len(f.Data) == 4
}

func (f Frame) IsReadResponse() bool {
	return f.Function == FunctionReadHoldingRegisters && len(f.Data) >= 3 && int(f.Data[0])+1 == len(f.Data)
}

func (f Frame) ReadRequest() (start, quantity uint16, ok bool) {
	if !f.IsReadRequest() {
		return 0, 0, false
	}
	return binary.BigEndian.Uint16(f.Data[0:2]), binary.BigEndian.Uint16(f.Data[2:4]), true
}

func (f Frame) Write() (start uint16, values []uint16, ok bool) {
	switch f.Function {
	case FunctionWriteSingleRegister:
		if len(f.Data) != 4 {
			return 0, nil, false
		}
		return binary.BigEndian.Uint16(f.Data[:2]), []uint16{binary.BigEndian.Uint16(f.Data[2:4])}, true
	case FunctionWriteMultipleRegister:
		if len(f.Data) < 5 || int(f.Data[4])+5 != len(f.Data) || f.Data[4]%2 != 0 {
			return 0, nil, false
		}
		start = binary.BigEndian.Uint16(f.Data[:2])
		values = make([]uint16, 0, int(f.Data[4])/2)
		for i := 5; i < len(f.Data); i += 2 {
			values = append(values, binary.BigEndian.Uint16(f.Data[i:i+2]))
		}
		return start, values, true
	default:
		return 0, nil, false
	}
}

func CRC16(data []byte) uint16 {
	crc := uint16(0xffff)
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xa001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

func validFrame(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	got := binary.LittleEndian.Uint16(b[len(b)-2:])
	return CRC16(b[:len(b)-2]) == got
}

// StreamParser handles arbitrary TCP chunk boundaries and can emit multiple RTU
// frames from one read. It deliberately supports only the function codes used
// by the observed RTC traffic; unknown bytes are discarded one at a time.
type StreamParser struct {
	buf       []byte
	Slave     byte
	Discarded int64
}

func NewStreamParser(slave byte) *StreamParser { return &StreamParser{Slave: slave} }

func (p *StreamParser) Feed(chunk []byte) []Frame {
	p.buf = append(p.buf, chunk...)
	frames := make([]Frame, 0)
	for {
		if len(p.buf) < 4 {
			break
		}
		if p.Slave != 0 && p.buf[0] != p.Slave {
			p.buf = p.buf[1:]
			p.Discarded++
			continue
		}
		fn := p.buf[1]
		frameLen := 0
		switch fn {
		case FunctionReadHoldingRegisters:
			// An FC03 request is always 8 bytes. Test it first: start-address high
			// bytes can otherwise resemble a response byte-count.
			if len(p.buf) >= 8 && validFrame(p.buf[:8]) {
				frameLen = 8
			} else if len(p.buf) >= 3 {
				bc := int(p.buf[2])
				if bc >= 2 && bc <= 250 && bc%2 == 0 {
					frameLen = 5 + bc
				}
			}
		case FunctionWriteSingleRegister:
			frameLen = 8
		case FunctionWriteMultipleRegister:
			if len(p.buf) >= 8 && validFrame(p.buf[:8]) {
				frameLen = 8
			} else if len(p.buf) >= 7 {
				frameLen = 9 + int(p.buf[6])
			}
		default:
			p.buf = p.buf[1:]
			p.Discarded++
			continue
		}
		if frameLen == 0 || len(p.buf) < frameLen {
			break
		}
		candidate := p.buf[:frameLen]
		if !validFrame(candidate) {
			p.buf = p.buf[1:]
			p.Discarded++
			continue
		}
		data := append([]byte(nil), candidate[2:frameLen-2]...)
		frames = append(frames, Frame{Slave: candidate[0], Function: fn, Data: data, Raw: append([]byte(nil), candidate...)})
		p.buf = p.buf[frameLen:]
	}
	return frames
}

func (f Frame) String() string {
	return fmt.Sprintf("slave=%d function=0x%02x raw=% x", f.Slave, f.Function, f.Raw)
}
