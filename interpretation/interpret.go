package interpretation

import (
	"fmt"

	"heatpump/registers"
)

type Value struct {
	Address    uint16  `json:"address"`
	Name       string  `json:"name"`
	Raw        uint16  `json:"raw"`
	Value      float64 `json:"value"`
	Unit       string  `json:"unit,omitempty"`
	Confidence int     `json:"confidence"`
	Source     string  `json:"source"`
}

// Interpret is Layer 2: it applies catalogue metadata to a raw block without
// changing or discarding the original words.
func Interpret(block *registers.Block) map[string]Value {
	out := make(map[string]Value)
	for address, def := range registers.Catalogue {
		raw, ok := block.Get(address)
		if !ok {
			continue
		}
		var n float64
		if def.DataType == registers.Signed16 {
			n = float64(int16(raw))
		} else {
			n = float64(raw)
		}
		n = n*def.Scale + def.Offset
		out[fmt.Sprintf("%d", address)] = Value{Address: address, Name: def.Name, Raw: raw, Value: n, Unit: def.Unit, Confidence: def.Confidence, Source: def.Source}
	}
	return out
}
