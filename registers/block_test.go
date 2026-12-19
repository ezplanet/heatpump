package registers

import (
	"testing"
	"time"

	"heatpump/modbus"
)

func TestBlockUsesActualAddresses(t *testing.T) {
	f := modbus.Frame{Slave: 1, Function: 3, Data: []byte{4, 0x01, 0x5e, 0xff, 0x9c}}
	b, err := FromRead(405, f, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := b.Get(405); !ok || got != 350 {
		t.Fatalf("405=%d %v", got, ok)
	}
	if got, ok := b.Get(406); !ok || got != 0xff9c {
		t.Fatalf("406=%x %v", got, ok)
	}
	if _, ok := b.Get(404); ok {
		t.Fatal("address outside block found")
	}
}
