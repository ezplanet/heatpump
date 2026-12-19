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
