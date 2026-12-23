package agree_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// All times in these tests are seconds from the injection.
const (
	windowEnd = 4500.0 // 75 minutes
	dataEnd   = windowEnd + 90
	within    = time.Minute
)

var injected = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func at(seconds float64) time.Time {
	return injected.Add(time.Duration(seconds * float64(time.Second)))
}

func pending(s float64) result.Change  { return result.Change{At: at(s), State: "pending"} }
func firing(s float64) result.Change   { return result.Change{At: at(s), State: "firing"} }
func inactive(s float64) result.Change { return result.Change{At: at(s), State: "inactive"} }

func alert(name string, changes ...result.Change) result.Alert {
	return result.Alert{Labels: map[string]string{"alertname": name}, Changes: changes}
}

func list(alerts ...result.Alert) []result.Alert { return alerts }

func compare(live, replayed []result.Alert) result.Agreement {
	return agree.Compare(live, replayed, at(0), at(windowEnd), at(dataEnd), within)
}

// healthy adds the Watchdog, which fires all the time on a side that works.
func healthy(alerts []result.Alert) []result.Alert {
	return append(list(alert("Watchdog", firing(-600))), alerts...)
}

func TestCompare(t *testing.T) {
	short := list(alert("A", firing(100), inactive(130)))
	from := func(s float64) []result.Alert { return list(alert("A", firing(s), inactive(s+600))) }
	until := func(s float64) []result.Alert { return list(alert("A", firing(100), inactive(s))) }
	open := list(alert("A", firing(100)))
	three := list(alert("A", firing(100), inactive(200), firing(500), inactive(600), firing(900), inactive(1000)))
	two := list(alert("A", firing(100), inactive(200), firing(900), inactive(1000)))

	for _, c := range []struct {
		name                   string
		live, replayed         []result.Alert
		compared, differences  int
		largest                float64
		pendingsWithoutPartner int
	}{
		{name: "nothing but the Watchdog"},
		{name: "the same firing", live: short, replayed: short, compared: 1},
		{name: "live only, for 30 s", live: short, differences: 1},
		{name: "replay only", replayed: short, differences: 1},
		{name: "other labels", live: short, replayed: list(alert("B", firing(100), inactive(130))), differences: 2},

		{name: "starts 60 s apart", live: from(100), replayed: from(160), compared: 1, largest: 60},
		{name: "starts 61 s apart", live: from(100), replayed: from(161), differences: 2},
		{name: "ends 60 s apart", live: until(700), replayed: until(640), compared: 1, largest: 60},
		{name: "ends 61 s apart", live: until(639), replayed: until(700), differences: 2},
		{name: "start and end apart, the start more", live: from(140), replayed: until(720), compared: 1, largest: 40},

		{name: "partner starts after the window", live: from(windowEnd), replayed: from(windowEnd + 59), compared: 1, largest: 59},
		{name: "partner starts before the injection", live: from(5), replayed: from(-25), compared: 1, largest: 30},
		{name: "only the replay starts in the window", live: from(-25), replayed: from(5), compared: 1, largest: 30},
		{name: "both outside the window", live: from(-100), replayed: from(-90), largest: 0},
		{name: "starts at the injection", live: from(0)},
		{name: "starts 1 ms after the injection", live: from(0.001), differences: 1},
		{name: "starts at the end of the window", replayed: from(windowEnd), differences: 1},
		{name: "starts 1 ms after the window", replayed: from(windowEnd + 0.001)},

		{name: "open, the other ended 50 s before the data", live: open, replayed: until(dataEnd - 50), compared: 1, largest: 50},
		{name: "open, the other ended 70 s before the data", live: open, replayed: until(dataEnd - 70), differences: 2},

		{name: "three firings and two", live: three, replayed: two, compared: 2, differences: 1},
		{name: "two firings and three", live: two, replayed: three, compared: 2, differences: 1},
		{name: "three on each side", live: three, replayed: three, compared: 3},

		{
			name:     "the largest gap is kept, not the last",
			live:     list(alert("A", firing(100), inactive(200), firing(500), inactive(600))),
			replayed: list(alert("A", firing(150), inactive(210), firing(510), inactive(600))),
			compared: 2, largest: 50,
		},

		{
			name:     "two rules, one after the other",
			live:     until(700),
			replayed: list(alert("A", firing(100), inactive(400)), alert("A", firing(400), inactive(700))),
			compared: 1,
		},
		{
			name:     "two rules, one inside the other",
			live:     list(alert("A", firing(100), inactive(700)), alert("A", firing(200), inactive(300))),
			replayed: until(700),
			compared: 1,
		},
		{
			name:     "two rules, overlapping, the later one first in the list",
			live:     list(alert("A", firing(400), inactive(700)), alert("A", firing(100), inactive(500))),
			replayed: until(700),
			compared: 1,
		},

		// Both start at 100. The one that ends first is put aside, and the next one fits.
		{
			name:     "a flicker before the firing, live",
			live:     list(alert("A", firing(100), inactive(110), firing(130), inactive(600))),
			replayed: until(600),
			compared: 1, differences: 1, largest: 30,
		},
		{
			name:     "a flicker before the firing, replay",
			live:     until(600),
			replayed: list(alert("A", firing(100), inactive(110), firing(130), inactive(600))),
			compared: 1, differences: 1, largest: 30,
		},

		// The starts are close and the ends are not. The one that ends first is put aside.
		{
			name:     "a short firing before the partner, starts before the injection",
			live:     list(alert("A", firing(-31), inactive(600))),
			replayed: list(alert("A", firing(-30), inactive(-0.5), firing(29), inactive(600))),
			compared: 1, largest: 60,
		},
		{
			name:     "a short firing before the partner, at the end of the window",
			live:     list(alert("A", firing(4495))),
			replayed: list(alert("A", firing(4505), inactive(4515), firing(4530))),
			compared: 1, largest: 35,
		},
		{
			name:     "a short firing before the partner, starting earlier",
			live:     until(600),
			replayed: list(alert("A", firing(110), inactive(130), firing(150), inactive(600))),
			compared: 1, differences: 1, largest: 50,
		},

		// The first two firings fit, but only the second live one needs a partner.
		{
			name:     "the partner goes to the firing that needs it",
			live:     list(alert("A", firing(-30), inactive(-20), firing(10), inactive(30))),
			replayed: list(alert("A", firing(5), inactive(20))),
			compared: 1, largest: 10,
		},
		{
			name:     "the partner goes to the firing that needs it, replay",
			live:     list(alert("A", firing(5), inactive(20))),
			replayed: list(alert("A", firing(-30), inactive(-20), firing(10), inactive(30))),
			compared: 1, largest: 10,
		},

		{name: "pending on one side", live: list(alert("A", pending(100), inactive(130))), pendingsWithoutPartner: 1},
		{name: "still pending at the end of the data", replayed: list(alert("A", pending(100))), pendingsWithoutPartner: 1},
		{
			name:     "pending, starts 60 s apart, ends far apart",
			live:     list(alert("A", pending(100), inactive(130))),
			replayed: list(alert("A", pending(160), inactive(900))),
		},
		{
			name:                   "pending, starts 61 s apart",
			live:                   list(alert("A", pending(100), inactive(130))),
			replayed:               list(alert("A", pending(161), inactive(200))),
			pendingsWithoutPartner: 2,
		},
		{
			name:     "pending, the partner goes to the time that needs it",
			live:     list(alert("A", pending(-30), inactive(-20), pending(10), inactive(30))),
			replayed: list(alert("A", pending(5), inactive(20))),
		},
		{name: "pending before the window", live: list(alert("A", pending(-30), inactive(130)))},
		{
			name:     "pending before firing is not only pending",
			live:     list(alert("A", pending(100), firing(400), inactive(700))),
			replayed: list(alert("A", firing(400), inactive(700))),
			compared: 1,
		},
		{
			name: "only pending before and after a firing of the same alert",
			live: list(alert("A", pending(100), inactive(130), firing(500), inactive(700),
				pending(900), inactive(930), pending(1100), inactive(1130))),
			replayed:               list(alert("A", firing(500), inactive(700))),
			compared:               1,
			pendingsWithoutPartner: 3,
		},
		{
			name:        "pending live, firing in the replay",
			live:        list(alert("A", pending(100), inactive(400))),
			replayed:    list(alert("A", pending(100), firing(200), inactive(400))),
			differences: 1, pendingsWithoutPartner: 1,
		},
		{
			name:     "one rule fires while another is pending",
			live:     list(alert("A", pending(100), inactive(700)), alert("A", firing(400), inactive(700))),
			replayed: list(alert("A", pending(100), firing(400), inactive(700))),
			compared: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := compare(healthy(c.live), healthy(c.replayed))
			if got.Compared != c.compared || len(got.Differences) != c.differences ||
				got.LargestSeconds != c.largest || got.PendingDifferences != c.pendingsWithoutPartner {
				t.Errorf("got compared %d, differences %v, largest %v, pending %d; want %d, %d, %v, %d",
					got.Compared, got.Differences, got.LargestSeconds, got.PendingDifferences,
					c.compared, c.differences, c.largest, c.pendingsWithoutPartner)
			}
			if got.Same != (c.differences == 0) {
				t.Errorf("same is %t with differences %v", got.Same, got.Differences)
			}
		})
	}
}

func TestWatchdog(t *testing.T) {
	dog := func(changes ...result.Change) []result.Alert { return list(alert("Watchdog", changes...)) }
	good := dog(firing(-600))
	other := list(result.Alert{Labels: map[string]string{"alertname": "Watchdog", "a": "b"}, Changes: good[0].Changes})

	for _, c := range []struct {
		name           string
		live, replayed []result.Alert
		differences    int
	}{
		{name: "on both sides", live: good, replayed: good},
		{name: "exactly the window", live: dog(firing(0), inactive(windowEnd)), replayed: good},
		{name: "not on either side", differences: 1},
		{name: "not live", replayed: good, differences: 1},
		{name: "not in the replay", live: good, differences: 1},
		{name: "starts late", live: dog(firing(0.001)), replayed: good, differences: 1},
		{name: "stops early", live: good, replayed: dog(firing(-600), inactive(windowEnd-0.001)), differences: 1},
		{name: "stops and comes back", live: dog(firing(-600), inactive(100), firing(130)), replayed: good, differences: 1},
		{name: "other labels on one side", live: good, replayed: other, differences: 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := compare(c.live, c.replayed)
			if len(got.Differences) != c.differences || got.Compared != 0 || got.Same != (c.differences == 0) {
				t.Errorf("got %+v, want %d differences and nothing compared", got, c.differences)
			}
		})
	}
}

// The whole text, because people read it, and in the order of the labels.
func TestDifferences(t *testing.T) {
	got := compare(
		list(alert("B", firing(100), inactive(130))),
		list(alert("A", firing(200.5))),
	)
	want := []result.Difference{
		{Labels: map[string]string{"alertname": "A"}, Text: "fires in the replay from 2026-01-01T12:03:20.500Z to 2026-01-01T13:16:30.000Z, and no live firing fits"},
		{Labels: map[string]string{"alertname": "B"}, Text: "fires live from 2026-01-01T12:01:40.000Z to 2026-01-01T12:02:10.000Z, and no firing in the replay fits"},
		{Labels: map[string]string{"alertname": "Watchdog"}, Text: "no Watchdog on either side"},
	}
	if !reflect.DeepEqual(got.Differences, want) {
		t.Errorf("got %+v\nwant %+v", got.Differences, want)
	}

	got = compare(healthy(nil), nil)
	want = []result.Difference{
		{Labels: map[string]string{"alertname": "Watchdog"}, Text: "the Watchdog does not fire all through the window, in the replay"},
	}
	if !reflect.DeepEqual(got.Differences, want) {
		t.Errorf("got %+v\nwant %+v", got.Differences, want)
	}
	got = compare(nil, healthy(nil))
	want[0].Text = "the Watchdog does not fire all through the window, live"
	if !reflect.DeepEqual(got.Differences, want) {
		t.Errorf("got %+v\nwant %+v", got.Differences, want)
	}

	// A nil list would be written as null, which the reader of our files refuses.
	if same := compare(healthy(nil), healthy(nil)); same.Differences == nil {
		t.Error("differences is nil, want an empty list")
	}
}
