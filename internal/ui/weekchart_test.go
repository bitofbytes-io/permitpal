package ui

import (
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestWeekChartScale(t *testing.T) {
	for _, tt := range []struct {
		logged, scale float64
		labels        []string
	}{
		{0, 10, []string{"0", "10"}},
		{10, 10, []string{"0", "10"}},
		{11, 11, []string{"0", "10"}},
		{12, 12, []string{"0", "10"}},
		{1000, 1000, []string{"10", "1000"}},
		{13.2, 14, []string{"0", "10", "14"}},
		{30, 30, []string{"0", "10", "30"}},
	} {
		week := model.WeekCreditBar{
			Starts:        time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC),
			LoggedTotal:   tt.logged,
			CreditedTotal: min(tt.logged, model.WeeklyHourCap),
			Capped:        tt.logged > model.WeeklyHourCap,
		}
		draw := drawWeekChart(model.WeekCreditChart{Weeks: []model.WeekCreditBar{week}})
		var labels []string
		for _, label := range draw.Labels {
			labels = append(labels, label.Text)
		}
		if !slices.Equal(labels, tt.labels) {
			t.Errorf("%g hours: axis labels = %v, want %v", tt.logged, labels, tt.labels)
		}
		baseline := coord(t, draw.Axis.Y1)
		capFraction := (baseline - coord(t, draw.CapLine.Y1)) / (baseline - weekPlotTop)
		if want := model.WeeklyHourCap / tt.scale; math.Abs(capFraction-want) > 0.01 {
			t.Errorf("%g hours: cap at %.3f of the plot, want %.3f", tt.logged, capFraction, want)
		}
	}
}

func TestWeekChartDrawsRepresentativeWeeks(t *testing.T) {
	start := time.Date(2026, 7, 27, 0, 0, 0, 0, time.UTC)
	draw := drawWeekChart(model.WeekCreditChart{Weeks: []model.WeekCreditBar{
		{Starts: start, LoggedTotal: 5, CreditedTotal: 5, LoggedNight: 2, CreditedNight: 2},
		{Starts: start.AddDate(0, 0, 7), LoggedTotal: 14, CreditedTotal: 10, LoggedNight: 12, CreditedNight: 10, Capped: true},
		{Starts: start.AddDate(0, 0, 14)},
	}})
	if len(draw.Columns) != 3 {
		t.Fatalf("got %d columns, want 3", len(draw.Columns))
	}
	uncapped, capped, empty := draw.Columns[0], draw.Columns[1], draw.Columns[2]
	if uncapped.Month.Text != "Jul" || capped.Month.Text != "Aug" || empty.Month.Text != "" {
		t.Error("only the first week and the first week of August should have month labels")
	}
	if uncapped.Flag != "" || capped.Flag == "" || empty.Flag != "" {
		t.Error("only the week over the cap should have a flag")
	}
	if len(empty.Bars) != 0 {
		t.Errorf("empty week drew %d bars", len(empty.Bars))
	}

	type bar struct{ top, height float64 }
	findBar := func(column weekChartColumn, kind string) bar {
		t.Helper()
		for _, b := range column.Bars {
			if b.Class == "week-bar week-bar--"+kind {
				return bar{coord(t, b.Y), coord(t, b.H)}
			}
		}
		t.Fatalf("%s: missing %s bar", column.Title, kind)
		return bar{}
	}
	full := findBar(uncapped, "credited")
	if findBar(uncapped, "logged").height != full.height || findBar(uncapped, "night").height >= full.height {
		t.Error("the 5-hour week should show full credit with a shorter night bar")
	}
	credit := findBar(capped, "credited")
	if math.Abs(credit.top-coord(t, draw.CapLine.Y1)) > 0.1 || math.Abs(credit.top+credit.height-coord(t, draw.Axis.Y1)) > 0.15 {
		t.Errorf("capped credit should span the cap line to the baseline, got %+v", credit)
	}
	if findBar(capped, "logged").height <= credit.height || findBar(capped, "night-logged").height <= findBar(capped, "night").height {
		t.Error("logged total and night hours should extend above their credited hours")
	}
}

func coord(t *testing.T, value string) float64 {
	t.Helper()
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		t.Fatalf("coordinate %q: %v", value, err)
	}
	return parsed
}
