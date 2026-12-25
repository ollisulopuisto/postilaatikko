//go:build linux

package helpercmd

import (
	"strings"
	"testing"
)

func TestEdgeUpdateTimerChecksEveryQuarterHour(t *testing.T) {
	service, timer := renderUpdateUnits("/home/p/bin/postilaatikko-helper", "edge")
	if !strings.Contains(service, "update --channel edge --restart") {
		t.Fatalf("service: %s", service)
	}
	if !strings.Contains(timer, "OnCalendar=*:0/15") {
		t.Fatalf("timer: %s", timer)
	}
	service, timer = renderUpdateUnits("/home/p/bin/postilaatikko-helper", "stable")
	if !strings.Contains(service, "update --channel stable --restart") || !strings.Contains(timer, "OnCalendar=daily") {
		t.Fatalf("stable units: %s %s", service, timer)
	}
}
