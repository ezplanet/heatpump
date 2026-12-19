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
