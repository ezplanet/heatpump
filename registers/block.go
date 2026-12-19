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

import (
	"encoding/binary"
	"fmt"
	"time"

	"heatpump/modbus"
)

// Block is Layer 1: raw register words indexed by their actual Modbus address.
type Block struct {
	Slave     byte
	Start     uint16
	Count     uint16
	Timestamp time.Time
	Raw       []byte
	Values    []uint16
}

func FromRead(start uint16, frame modbus.Frame, at time.Time) (*Block, error) {
	if !frame.IsReadResponse() {
		return nil, fmt.Errorf("not an FC03 response")
	}
	byteCount := int(frame.Data[0])
	if byteCount%2 != 0 || byteCount+1 != len(frame.Data) {
		return nil, fmt.Errorf("invalid FC03 response byte count")
	}
	values := make([]uint16, byteCount/2)
	for i := range values {
		values[i] = binary.BigEndian.Uint16(frame.Data[1+i*2 : 3+i*2])
	}
	return &Block{Slave: frame.Slave, Start: start, Count: uint16(len(values)), Timestamp: at, Raw: append([]byte(nil), frame.Raw...), Values: values}, nil
}

func (b *Block) Get(address uint16) (uint16, bool) {
	if address < b.Start || address >= b.Start+b.Count {
		return 0, false
	}
	return b.Values[address-b.Start], true
}

func (b *Block) RawMap() map[string]uint16 {
	out := make(map[string]uint16, len(b.Values))
	for i, v := range b.Values {
		out[fmt.Sprintf("%d", int(b.Start)+i)] = v
	}
	return out
}
