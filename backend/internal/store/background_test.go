package store

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

func TestBackgroundDomains(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tv := netip.MustParseAddr("192.168.1.60")
	start := time.Unix(1_800_000_000, 0).Truncate(time.Hour)
	// TV na rede por 3 dias: telemetria toda hora; YouTube só 2 h por noite.
	for h := 0; h < 72; h++ {
		at := start.Add(time.Duration(h) * time.Hour)
		if err := st.RecordQuery(ctx, at, tv, "nrdp25.logs.netflix.com", 1, 0); err != nil {
			t.Fatal(err)
		}
		if h%24 >= 20 && h%24 < 22 {
			st.RecordQuery(ctx, at.Add(time.Minute), tv, "rr1---sn.googlevideo.com", 1, 0)
			st.RecordQuery(ctx, at.Add(2*time.Minute), tv, "rr1---sn.googlevideo.com", 1, 0)
		}
	}
	now := start.Add(72 * time.Hour)
	devices, _ := st.DeviceCoverage(ctx, AllDevices)
	id := devices[0].ID

	before, _ := st.DeviceHits(ctx, id, start, now)
	if err := st.RefreshBackground(ctx, now); err != nil {
		t.Fatal(err)
	}
	after, _ := st.DeviceHits(ctx, id, start, now)
	if len(before) != 72+12 || len(after) != 12 {
		t.Fatalf("consultas antes/depois = %d/%d", len(before), len(after))
	}
	for _, h := range after {
		if h.Domain != "rr1---sn.googlevideo.com" {
			t.Errorf("sobrou domínio de segundo plano: %s", h.Domain)
		}
	}
}
