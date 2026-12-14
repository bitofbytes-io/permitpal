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
	tests := []struct {
		name       string
		logged     float64
		wantScale  float64
		wantLabels []string
	}{
		{"zero hours keep the cap at the top", 0, 10, []string{"0", "10"}},
		{"exact cap keeps the cap at the top", 10, 10, []string{"0", "10"}},
		{"fractional overage rounds up to the next hour", 13.2, 14, []string{"0", "10", "14"}},
		{"large overage labels the new top", 30, 30, []string{"0", "10", "30"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			week := model.WeekCreditBar{Starts: weekOf(time.August, 3), LoggedTotal: tt.logged, CreditedTotal: min(tt.logged, model.WeeklyHourCap), Capped: tt.logged > model.WeeklyHourCap}
			draw := drawWeekChart(model.WeekCreditChart{Weeks: []model.WeekCreditBar{week}})
			var labels []string
			for _, label := range draw.Labels {
				labels = append(labels, label.Text)
			}
			if !slices.Equal(labels, tt.wantLabels) {
				t.Errorf("axis labels = %v, want %v", labels, tt.wantLabels)
			}
			baseline := coord(t, draw.Axis.Y1)
			plotHeight := baseline - weekPlotTop
			if got := (baseline - coord(t, draw.CapLine.Y1)) / plotHeight; math.Abs(got-model.WeeklyHourCap/tt.wantScale) > 0.01 {
				t.Errorf("cap line sits at %.3f of the plot, want %.3f", got, model.WeeklyHourCap/tt.wantScale)
			}
			if got := barHeight(t, draw.Columns[0], "logged") / plotHeight; math.Abs(got-tt.logged/tt.wantScale) > 0.01 {
				t.Errorf("logged bar fills %.3f of the plot, want %.3f", got, tt.logged/tt.wantScale)
			}
		})
	}
}

func TestWeekChartDrawsRepresentativeWeeks(t *testing.T) {
	draw := drawWeekChart(model.WeekCreditChart{Weeks: []model.WeekCreditBar{
		{Starts: weekOf(time.July, 27), LoggedTotal: 5, CreditedTotal: 5, LoggedNight: 2, CreditedNight: 2},
		{Starts: weekOf(time.August, 3), LoggedTotal: 14, CreditedTotal: 10, LoggedNight: 4, CreditedNight: 3, Capped: true},
		{Starts: weekOf(time.August, 10)},
		{Starts: weekOf(time.August, 17), LoggedTotal: 3, CreditedTotal: 3},
	}})
	if len(draw.Columns) != 4 {
		t.Fatalf("got %d columns, want 4", len(draw.Columns))
	}
	uncapped, capped, empty, light := draw.Columns[0], draw.Columns[1], draw.Columns[2], draw.Columns[3]

	var months []string
	for i, column := range draw.Columns {
		months = append(months, column.Month.Text)
		if (column.Flag != "") != (i == 1) {
			t.Errorf("column %d flag = %q, want a flag only on the capped week", i, column.Flag)
		}
		if i > 0 && coord(t, column.Day.X) <= coord(t, draw.Columns[i-1].Day.X) {
			t.Errorf("column %d is not right of column %d", i, i-1)
		}
	}
	if want := []string{"Jul", "Aug", "", ""}; !slices.Equal(months, want) {
		t.Errorf("month labels = %q, want %q", months, want)
	}

	if barHeight(t, uncapped, "logged") != barHeight(t, uncapped, "credited") {
		t.Error("an uncapped week should credit everything it logged")
	}
	if barHeight(t, capped, "logged") <= barHeight(t, capped, "credited") || barHeight(t, capped, "night-logged") <= barHeight(t, capped, "night") {
		t.Error("a capped week should show logged hours above its credited hours")
	}
	if !(barHeight(t, capped, "credited") > barHeight(t, uncapped, "credited") && barHeight(t, uncapped, "credited") > barHeight(t, light, "credited")) {
		t.Error("credited bars should grow with credited hours")
	}
	if i := slices.IndexFunc(capped.Bars, func(bar weekChartBar) bool { return bar.Class == "week-bar week-bar--credited" }); i < 0 {
		t.Error("capped week has no credited bar")
	} else if top, bottom := coord(t, capped.Bars[i].Y), coord(t, capped.Bars[i].Y)+coord(t, capped.Bars[i].H); math.Abs(top-coord(t, draw.CapLine.Y1)) > 0.15 || math.Abs(bottom-coord(t, draw.Axis.Y1)) > 0.15 {
		t.Errorf("capped credit spans %.1f to %.1f, want the cap line at %s down to the axis at %s", top, bottom, draw.CapLine.Y1, draw.Axis.Y1)
	}
	if len(empty.Bars) != 0 || barHeight(t, light, "night") != 0 {
		t.Errorf("weeks without hours should draw no bars: empty %v, light %v", empty.Bars, light.Bars)
	}
}

func weekOf(month time.Month, day int) time.Time {
	return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC)
}

// barHeight returns the drawn height of one kind of bar, or zero when the column omits it.
func barHeight(t *testing.T, column weekChartColumn, kind string) float64 {
	t.Helper()
	for _, bar := range column.Bars {
		if bar.Class == "week-bar week-bar--"+kind {
			return coord(t, bar.H)
		}
	}
	return 0
}

func coord(t *testing.T, value string) float64 {
	t.Helper()
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		t.Fatalf("coordinate %q: %v", value, err)
	}
	return parsed
}
