package core

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
)

func TestRemoteAnswers(t *testing.T) {
	v4, v6 := netip.MustParseAddr("192.168.1.5"), netip.MustParseAddr("2806::5")
	var all []RemoteAnswer
	for i, c := range []struct {
		r    cookieremote.Report
		want Verdict
	}{
		{cookieremote.Report{}, RemoteNo},
		{cookieremote.Report{V4: v4, V6: v6, VPN: true}, RemoteNo},
		{cookieremote.Report{V4: v4, Modem: cookieremote.ModemShared}, RemoteNo},
		{cookieremote.Report{V4: v4, V6: v6, Modem: cookieremote.ModemShared}, RemoteMaybe},
		{cookieremote.Report{V4: v4}, RemoteMaybe},
		{cookieremote.Report{V4: v4, Modem: cookieremote.ModemPublic}, RemoteMaybe},
	} {
		a := remoteFirst(c.r)
		if a.Verdict != c.want {
			t.Errorf("caso %d: %+v", i, a)
		}
		all = append(all, a)
	}
	for i, c := range []struct {
		s    cookieremote.Status
		want Verdict
	}{
		{cookieremote.Status{}, RemoteMaybe},
		{cookieremote.Status{Inside: true}, RemoteMaybe},
		{cookieremote.Status{Inside: true, Ended: true}, RemoteNo},
		{cookieremote.Status{Outside: true, V6: true, Ended: true}, RemoteYes},
		{cookieremote.Status{Outside: true, V4: true}, RemoteYes},
	} {
		a := RemoteResult(c.s)
		if a.Verdict != c.want {
			t.Errorf("resultado %d: %+v", i, a)
		}
		all = append(all, a)
	}
	for _, a := range all {
		for _, bad := range []string{"NAT", "puerto", "STUN", "UPnP"} {
			if strings.Contains(a.Title+a.Text, bad) {
				t.Errorf("palabra técnica %q en %q", bad, a.Text)
			}
		}
	}
}
