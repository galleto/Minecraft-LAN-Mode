package cookieremote

import (
	"net/netip"
	"testing"
)

func TestPassing(t *testing.T) {
	got := passingIn("26000000000000000000000000000005 02 40 00 00 wlan0\n26000000000000000000000000000006 02 40 00 01 wlan0\n26000000000000000000000000000007 02 40 00 21 wlan0\nfe800000000000000000000000000001 02 40 20 80 wlan0\n")
	if len(got) != 2 || !got[netip.MustParseAddr("2600::6")] || !got[netip.MustParseAddr("2600::7")] {
		t.Error(got)
	}
}
