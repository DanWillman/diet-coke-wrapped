package wrapped

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/stats"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

// Each persona scores 0–1: the measured figure divided by what counts as a
// strong showing, capped at 1. The highest score wins; ties go to the earlier
// persona in this list. Below Thresholds.MinPersonaScore, the fallback wins.
//
//	Can Purist            share of drinks from a vessel named "…can…"   strong at 80%
//	Fountain Connoisseur  share from a vessel named "…fountain…"        strong at 40%
//	The <H> Regular       share of timed drinks in the peak hour        strong at 25%
//	Night Owl             share of timed drinks 9 PM – 3:59 AM          strong at 25%
//	Flavor Explorer       share not in the top variety (≥3 varieties)   strong at 40%
//	Creature of Habit     share of the single most common combo         strong at 60%
//	                      (vessel + variety + location)
//	Refill Champion       refills per drink                             strong at 15%
//	Weekend Warrior       weekend daily rate ÷ weekday daily rate − 1   strong at +50%
type scored struct {
	key, name, reason string
	score             float64
}

func capped(x, strong float64) float64 {
	if strong <= 0 || x <= 0 {
		return 0
	}
	return math.Min(1, x/strong)
}

func pct(x float64) string { return fmt.Sprintf("%d%%", int(math.Round(x*100))) }

func hourName(h int) string {
	switch {
	case h == 0:
		return "Midnight"
	case h == 12:
		return "Noon"
	case h < 12:
		return fmt.Sprintf("%d AM", h)
	default:
		return fmt.Sprintf("%d PM", h-12)
	}
}

func choosePersona(es []store.Entry, s stats.Stats, n nameSet) Persona {
	total := float64(len(es))
	var cans, fountains, night, refills int
	combos := map[[3]int64]int{}
	for _, e := range es {
		v := strings.ToLower(n.vessel[e.VesselID])
		if strings.Contains(v, "can") {
			cans++
		}
		if strings.Contains(v, "fountain") {
			fountains++
		}
		if e.TimeKnown && e.LocalMinute != nil {
			if h := *e.LocalMinute / 60; h >= 21 || h < 4 {
				night++
			}
		}
		if e.IsRefill {
			refills++
		}
		combos[[3]int64{e.VesselID, e.VarietyID, e.LocationID}]++
	}
	timed := float64(s.TimedDrinks)

	var ps []scored
	add := func(key, name string, score float64, reason string) {
		ps = append(ps, scored{key, name, reason, score})
	}

	canShare := float64(cans) / total
	add("can_purist", "The Can Purist", capped(canShare, 0.8), fmt.Sprintf("%s of your drinks came from a can.", pct(canShare)))

	fShare := float64(fountains) / total
	add("fountain", "Fountain Connoisseur", capped(fShare, 0.4), fmt.Sprintf("%s of your drinks came from a fountain.", pct(fShare)))

	if s.PeakHour != nil && timed > 0 {
		h := s.PeakHour.Hour
		sh := float64(s.PeakHour.Count) / timed
		add("regular", fmt.Sprintf("The %s Regular", hourName(h)), capped(sh, 0.25),
			fmt.Sprintf("%s of your timed drinks landed in the %s hour.", pct(sh), hourPhrase(h)))
	}

	if timed >= float64(stats.Thresholds.MinTimedForPeakHour) {
		sh := float64(night) / timed
		add("night_owl", "Night Owl", capped(sh, 0.25), fmt.Sprintf("%s of your timed drinks came after 9 PM.", pct(sh)))
	}

	if len(s.Varieties) >= 3 {
		other := 1 - s.Varieties[0].Share
		add("explorer", "Flavor Explorer", capped(other, 0.4),
			fmt.Sprintf("%d flavors, and %s of your drinks weren't %s.", len(s.Varieties), pct(other), s.Varieties[0].Name))
	}

	var best [3]int64
	bestN := -1
	for k, c := range combos {
		if c > bestN || (c == bestN && (k[0] < best[0] || (k[0] == best[0] && (k[1] < best[1] || (k[1] == best[1] && k[2] < best[2]))))) {
			best, bestN = k, c
		}
	}
	cShare := float64(bestN) / total
	add("habit", "Creature of Habit", capped(cShare, 0.6), fmt.Sprintf("%s of your drinks were the same order: %s, %s, %s.",
		pct(cShare), n.vessel[best[0]], n.variety[best[1]], strings.ToLower(n.location[best[2]])))

	rShare := float64(refills) / total
	add("refill", "Refill Champion", capped(rShare, 0.15), fmt.Sprintf("%d refills claimed, about one for every %d drinks.",
		refills, int(math.Round(1/math.Max(rShare, 1e-9)))))

	if wk, we := dayCounts(s.From, s.To); wk > 0 && we > 0 {
		var wkN, weN int
		for _, e := range es {
			d, _ := time.Parse(time.DateOnly, e.LocalDate)
			if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
				weN++
			} else {
				wkN++
			}
		}
		if wkN > 0 {
			ratio := (float64(weN) / float64(we)) / (float64(wkN) / float64(wk))
			add("weekend", "Weekend Warrior", capped(ratio-1, 0.5),
				fmt.Sprintf("You averaged %.1f a day on weekends and %.1f on weekdays.", float64(weN)/float64(we), float64(wkN)/float64(wk)))
		}
	}

	win := -1
	for i, p := range ps {
		if win < 0 || p.score > ps[win].score {
			win = i
		}
	}
	if ps[win].score < Thresholds.MinPersonaScore {
		return Persona{Key: "steady", Name: "The Steady Sipper", Score: 1,
			Reason: fmt.Sprintf("No single habit ran the show: %.1f a day, your way.", s.AvgPerDay), RunnersUp: runnersUp(ps, -1)}
	}
	p := ps[win]
	return Persona{Key: p.key, Name: p.name, Reason: p.reason, Score: math.Round(p.score*100) / 100, RunnersUp: runnersUp(ps, win)}
}

func hourPhrase(h int) string {
	if h == 0 || h == 12 {
		return strings.ToLower(hourName(h))
	}
	return hourName(h)
}

// runnersUp lists the next two personas that also cleared the bar, by score.
func runnersUp(ps []scored, win int) []string {
	out := []string{}
	used := map[int]bool{win: true}
	for len(out) < 2 {
		next := -1
		for i, p := range ps {
			if !used[i] && p.score >= Thresholds.MinPersonaScore && (next < 0 || p.score > ps[next].score) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		used[next] = true
		out = append(out, ps[next].name)
	}
	return out
}

// dayCounts counts weekdays and weekend days in [from, to].
func dayCounts(from, to string) (weekdays, weekends int) {
	f, err1 := time.Parse(time.DateOnly, from)
	t, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil {
		return 0, 0
	}
	for d := f; !d.After(t); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			weekends++
		} else {
			weekdays++
		}
	}
	return
}
