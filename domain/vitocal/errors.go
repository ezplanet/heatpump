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

package vitocal

import "time"

// HistoricalError is one entry from the controller's experimentally observed
// five-word record at register 980. Word 0 is retained but intentionally unnamed.
type HistoricalError struct {
	Selector      uint16    `json:"selector"`
	SelectorKnown bool      `json:"selector_known"`
	Unknown       uint16    `json:"unknown"`
	Index         uint16    `json:"index"`
	Code          uint16    `json:"code"`
	TimestampUTC  time.Time `json:"timestamp_utc"`
	TimestampRaw  [2]uint16 `json:"timestamp_raw"`
	UnixTimestamp uint32    `json:"unix_timestamp"`
	Raw           [5]uint16 `json:"raw"`
}

type Errors struct {
	Error1 uint16 `json:"error_1"`
	Error2 uint16 `json:"error_2"`
	Error3 uint16 `json:"error_3"`
	Error4 uint16 `json:"error_4"`
	Error5 uint16 `json:"error_5"`
}
