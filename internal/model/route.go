package model

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

//go:embed route64.json
var routeJSON []byte

var route struct {
	Points [][3]float64 `json:"pts"` // x, y and distance fraction on the real road
	Knots  [][2]float64 `json:"KN"`  // hours and distance fraction
}

// The simplified SVG has a different arc length from the highway. Only the
// animation uses this index. Stops and the saved car position use real distance.
var drawn []float64

func init() {
	if err := json.Unmarshal(routeJSON, &route); err != nil {
		panic(err)
	}
	drawn = make([]float64, len(route.Points))
	for i, p := range route.Points[1:] {
		prev := route.Points[i]
		drawn[i+1] = drawn[i] + math.Hypot(p[0]-prev[0], p[1]-prev[1])
	}
}

type RouteStop struct {
	Name    string
	Minutes int
}

// Leave out towns too close together to use on the sign.
var stops = []RouteStop{
	{"Hayesville", 80}, {"Franklin", 270}, {"Highlands", 379}, {"Brevard", 600},
	{"Hendersonville", 728}, {"Rutherfordton", 964}, {"Morganton", 1168}, {"Lenoir", 1268},
	{"Statesville", 1530}, {"Lexington", 1800}, {"Asheboro", 1937}, {"Siler City", 2105},
	{"Raleigh", 2384}, {"Rocky Mount", 2700}, {"Williamston", 3009}, {"Plymouth", 3139},
	{"Columbia", 3342}, {"Manteo", 3600},
}

func NextStops(minutes int) []RouteStop {
	var next []RouteStop
	for _, stop := range stops {
		if minutes < stop.Minutes && (len(next) < 2 || stop.Minutes == 3600) {
			next = append(next, stop)
		}
	}
	return next
}

func RouteAway(stop RouteStop, minutes int) int {
	return max(5, (stop.Minutes-minutes+2)/5*5)
}

func RouteFraction(minutes int) float64 {
	h := float64(max(0, minutes)) / 60
	for i, b := range route.Knots[1:] {
		if h <= b[0] {
			a := route.Knots[i]
			return a[1] + (b[1]-a[1])*(h-a[0])/(b[0]-a[0])
		}
	}
	return 1
}

func segment(minutes int) (int, float64) {
	t := RouteFraction(minutes)
	for i, b := range route.Points[1:] {
		if t <= b[2] {
			start := route.Points[i][2]
			return i, (t - start) / (b[2] - start)
		}
	}
	return len(route.Points) - 2, 1
}

func RoutePoint(minutes int) (x, y float64) {
	i, u := segment(minutes)
	a, b := route.Points[i], route.Points[i+1]
	return a[0] + u*(b[0]-a[0]), a[1] + u*(b[1]-a[1])
}

func RoutePath(from, to int) string {
	if from >= to {
		return ""
	}
	var path strings.Builder
	x, y := RoutePoint(from)
	fmt.Fprintf(&path, "M%.2f %.2f", x, y)
	start, end := RouteFraction(from), RouteFraction(to)
	for _, p := range route.Points {
		if p[2] > start && p[2] < end {
			fmt.Fprintf(&path, "L%.1f %.1f", p[0], p[1])
		}
	}
	x, y = RoutePoint(to)
	fmt.Fprintf(&path, "L%.2f %.2f", x, y)
	return path.String()
}

// RouteMarks gives the SVG length fraction at half-hour intervals.
func RouteMarks() [121]float64 {
	var marks [121]float64
	for j := range marks {
		i, u := segment(j * 30)
		d := drawn[i] + u*(drawn[i+1]-drawn[i])
		marks[j] = math.Round(d/drawn[len(drawn)-1]*1e6) / 1e6
	}
	return marks
}
