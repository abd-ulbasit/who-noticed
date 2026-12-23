package replay

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/value"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// states writes an ALERTS series: at minute i the sample that the i-th letter
// says. "1": active. "x": the marker that ends a series. " ": nothing.
func states(minutes string) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) {
		i := int(at / minute)
		if at%minute != 0 || i >= len(minutes) || minutes[i] == ' ' {
			return 0, false
		}
		if minutes[i] == 'x' {
			return math.Float64frombits(value.StaleNaN), true
		}
		return 1, true
	}
}

func was(labels map[string]string, changes ...any) result.Alert {
	alert := result.Alert{Labels: labels}
	for i := 0; i < len(changes); i += 2 {
		at := start.Add(time.Duration(changes[i].(int)) * minute)
		alert.Changes = append(alert.Changes, result.Change{At: at, State: changes[i+1].(string)})
	}
	return alert
}

func TestLiveAlerts(t *testing.T) {
	data := recorded(t, samples{
		// Pending, then firing from the same moment, then gone, then back.
		`ALERTS{alertname="A", alertstate="pending", job="s"}`: states("  11x     11x"),
		`ALERTS{alertname="A", alertstate="firing", job="s"}`:  states("    11x     11"),
		// Its end is never written: it counts as active still.
		`ALERTS{alertname="B", alertstate="firing"}`: states("111"),
		// Only an end: it was never seen active.
		`ALERTS{alertname="C", alertstate="firing"}`: states("     x"),
		// Starts after the range.
		`ALERTS{alertname="D", alertstate="firing"}`: states("                    11"),
		`ALERTS_FOR_STATE{alertname="A", job="s"}`:   states("1111"),
		`up{job="s"}`: always(1),
	})

	got, err := LiveAlerts(context.Background(), data, start, start.Add(19*minute))
	if err != nil {
		t.Fatal(err)
	}

	want := []result.Alert{
		was(map[string]string{"alertname": "A", "job": "s"},
			2, "pending", 4, "firing", 6, "inactive", 10, "pending", 12, "firing"),
		was(map[string]string{"alertname": "B"}, 0, "firing"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// A snapshot has more than one block, and one alert can be in both.
func TestLiveAlertsOverTwoBlocks(t *testing.T) {
	series := `ALERTS{alertname="A", alertstate="firing"}`
	data := record(t, t.TempDir(), 0, 4*minute, samples{series: states("11111")})
	record(t, data, 5*minute, 10*minute, samples{series: states("     1x")})

	got, err := LiveAlerts(context.Background(), data, start, start.Add(10*minute))

	want := []result.Alert{was(map[string]string{"alertname": "A"}, 0, "firing", 6, "inactive")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("error %v\ngot  %+v\nwant %+v", err, got, want)
	}
}

func TestLiveAlertsRefusesAnUnknownState(t *testing.T) {
	data := recorded(t, samples{`ALERTS{alertname="A", alertstate="resting"}`: always(1)})

	_, err := LiveAlerts(context.Background(), data, start, start.Add(30*minute))

	if err == nil || !strings.Contains(err.Error(), "no known alertstate") {
		t.Errorf("error %v", err)
	}
}

func TestLiveAlertsOfNone(t *testing.T) {
	got, err := LiveAlerts(context.Background(), recorded(t, goesDown), start, start.Add(30*minute))
	// Not nil: the reader of our files refuses a list written as null.
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("got %#v, error %v, want an empty list", got, err)
	}
	if _, err := LiveAlerts(context.Background(), t.TempDir(), start, start); err == nil {
		t.Error("no data: no error")
	}
}
