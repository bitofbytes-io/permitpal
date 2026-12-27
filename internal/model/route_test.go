package model

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestRoute(t *testing.T) {
	for _, tc := range []struct {
		minutes        int
		fraction, x, y float64
		sign           string
	}{
		{0, 0, 135.3, 420.4, "Hayesville 80;Franklin 270;Manteo 3600"},
		{45, .01324, 152.9, 425.8, "Hayesville 35;Franklin 225;Manteo 3555"},
		{600, .17648, 323.9, 393.4, "Hendersonville 130;Rutherfordton 365;Manteo 3000"},
		{1800, .50067, 684.1, 286.1, "Asheboro 135;Siler City 305;Manteo 1800"},
		{2310, .65310, 887.9, 301.4, "Raleigh 75;Rocky Mount 390;Manteo 1290"},
		{2384, .67521, 918.7, 300.8, "Rocky Mount 315;Williamston 625;Manteo 1215"},
		{2460, .69793, 947.6, 295.7, "Rocky Mount 240;Williamston 550;Manteo 1140"},
		{3342, .93397, 1265.5, 271.6, "Manteo 260"},
		{3599, .99974, 1349.3, 273.1, "Manteo 5"},
		{3600, 1, 1349.4, 273.5, ""},
		{4320, 1, 1349.4, 273.5, ""},
	} {
		m := tc.minutes
		f := RouteFraction(m)
		x, y := RoutePoint(m)
		var rows []string
		for _, s := range NextStops(m) {
			rows = append(rows, fmt.Sprintf("%s %d", s.Name, RouteAway(s, m)))
		}
		if math.Abs(f-tc.fraction) > .000005 || math.Abs(x-tc.x) > .05 || math.Abs(y-tc.y) > .05 || strings.Join(rows, ";") != tc.sign {
			t.Errorf("at %d: %.7f (%.3f, %.3f) %v, want %+v", m, f, x, y, rows, tc)
		}
	}
}

func TestDrawnRoute(t *testing.T) {
	marks := RouteMarks()
	if marks[0] != 0 || math.Abs(marks[77]-.64901) > .000005 || marks[120] != 1 {
		t.Fatal(marks)
	}
	for i, m := range marks[1:] {
		if m <= marks[i] {
			t.Fatalf("route moves backwards at %d", i)
		}
	}
	path := RoutePath(0, 3600)
	if !strings.HasPrefix(path, "M135.30 420.40") || !strings.HasSuffix(path, "L1349.40 273.50") || strings.Count(path, "L") != 319 || RoutePath(30, 30) != "" {
		t.Errorf("unexpected route: %s", path)
	}
}
