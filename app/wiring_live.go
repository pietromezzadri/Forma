package app

// The wiring sheet's extras: junction dots where wires of one net meet
// (so a dot means joined and a plain crossing means not), the schematic
// look (pins as stubs with their numbers, names inside, U1 / M1 …
// references), and the live signals while a study runs — each board pin's
// level or PWM duty, each part's state, the wires lit by their voltage.

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"forma/avr"
	"forma/doc"
	"forma/elec"
	"forma/geom"
)

// shJunction is a dot where three or more ways of one net meet.
type shJunction struct {
	at   geom.Vec2
	wire int // a wire of the net (for its colour)
}

// sheetJunctions finds where wires of one net branch: at a point where
// three or more distinct directions of that net leave (a wire's end on
// another's run, two wires parting from one terminal's stub, a corner
// shared by three), counting a terminal's pin as one of them.
func sheetJunctions(roots []string, routes [][]geom.Vec2, terms map[string]shTerm, c *doc.Circuit) []shJunction {
	const tol = 0.5
	type seg struct{ a, b geom.Vec2 }
	byNet := map[string][]int{}
	for i, r := range roots {
		if i < len(routes) {
			byNet[r] = append(byNet[r], i)
		}
	}
	nets := make([]string, 0, len(byNet))
	for n := range byNet {
		nets = append(nets, n)
	}
	sort.Strings(nets)
	var out []shJunction
	for _, n := range nets {
		wires := byNet[n]
		var segs []seg
		var pts []geom.Vec2
		for _, i := range wires {
			r := routes[i]
			for k := 1; k < len(r); k++ {
				if r[k].Sub(r[k-1]).Len() > tol {
					segs = append(segs, seg{r[k-1], r[k]})
				}
			}
			pts = append(pts, r...)
		}
		// the net's terminals: their pins lead into the parts
		pins := map[[2]int64]geom.Vec2{}
		for _, i := range wires {
			for _, ref := range []string{c.Wires[i].A, c.Wires[i].B} {
				if t, ok := terms[ref]; ok {
					pins[key2(t.at)] = geom.V2(-t.dir, 0)
				}
			}
		}
		seen := map[[2]int64]bool{}
		for _, p := range pts {
			k := key2(p)
			if seen[k] {
				continue
			}
			seen[k] = true
			var dirs []geom.Vec2
			add := func(d geom.Vec2) {
				d = d.Scale(1 / d.Len())
				for _, e := range dirs {
					if e.Sub(d).Len() < 1e-3 {
						return
					}
				}
				dirs = append(dirs, d)
			}
			if d, ok := pins[k]; ok {
				add(d)
			}
			for _, s := range segs {
				switch {
				case s.a.Sub(p).Len() < tol:
					add(s.b.Sub(s.a))
				case s.b.Sub(p).Len() < tol:
					add(s.a.Sub(s.b))
				case segDist(p, s.a, s.b) < tol:
					add(s.b.Sub(s.a))
					add(s.a.Sub(s.b))
				}
			}
			if len(dirs) >= 3 {
				out = append(out, shJunction{at: p, wire: wires[0]})
			}
		}
	}
	return out
}

func key2(p geom.Vec2) [2]int64 {
	return [2]int64{int64(math.Round(p.X * 4)), int64(math.Round(p.Y * 4))}
}

// chipPins are the board's pins as the ATmega328P has them: its pin number
// (0: not one of the chip's) and port.
var chipPins = map[string]struct {
	num  int
	port string
}{
	"5V": {7, "VCC"}, "GND": {8, "GND"}, "3V3": {0, ""}, "VIN": {0, ""},
	"D0": {2, "PD0"}, "D1": {3, "PD1"}, "D2": {4, "PD2"}, "D3": {5, "PD3"},
	"D4": {6, "PD4"}, "D5": {11, "PD5"}, "D6": {12, "PD6"}, "D7": {13, "PD7"},
	"D8": {14, "PB0"}, "D9": {15, "PB1"}, "D10": {16, "PB2"}, "D11": {17, "PB3"},
	"D12": {18, "PB4"}, "D13": {19, "PB5"},
	"A0": {23, "PC0"}, "A1": {24, "PC1"}, "A2": {25, "PC2"}, "A3": {26, "PC3"},
	"A4": {27, "PC4"}, "A5": {28, "PC5"},
}

// refPrefix is a schematic's reference letter for a kind of part.
var refPrefix = map[string]string{
	"driver": "U", "motor": "M", "servo": "M", "battery": "BT", "led": "D",
	"button": "SW", "switch": "SW", "pot": "RV", "resistor": "R",
}

// sheetRefs are the parts' schematic references (the board is U1), counted
// per letter in the circuit's order.
func sheetRefs(c *doc.Circuit) map[string]string {
	out := map[string]string{elec.Board: "U1"}
	n := map[string]int{"U": 1}
	for _, p := range c.Parts {
		pre := "X"
		if m := elec.Library[p.Model]; m != nil && refPrefix[m.Kind] != "" {
			pre = refPrefix[m.Kind]
		}
		n[pre]++
		out[p.Name] = fmt.Sprintf("%s%d", pre, n[pre])
	}
	return out
}

// pinNumber is what the schematic prints over a terminal's pin.
func pinNumber(b shBox, i int) string {
	if b.board {
		if p := chipPins[b.terms[i]]; p.num > 0 {
			return fmt.Sprint(p.num)
		}
		return ""
	}
	return fmt.Sprint(i + 1)
}

// boardPinOf is the chip pin behind a board terminal ("D9", "A0").
func boardPinOf(t string) (avr.Pin, bool) {
	var n int
	switch {
	case strings.HasPrefix(t, "D"):
		if _, err := fmt.Sscan(t[1:], &n); err != nil || n > 13 {
			return 0, false
		}
	case strings.HasPrefix(t, "A"):
		if _, err := fmt.Sscan(t[1:], &n); err != nil || n > 5 {
			return 0, false
		}
		n += 14
	default:
		return 0, false
	}
	return avr.D(n), true
}

// pinSignal is a board pin's live state: how far on it is (0..1, for a
// lamp beside it) and a word for it — HIGH, LOW, PWM 50 %, or what it
// reads as an input. ok is false for a pin nothing drives or reads.
func pinSignal(st *doc.Study, nw *elec.Network, t string) (on float64, label string, ok bool) {
	if st == nil {
		return 0, "", false
	}
	ref := elec.Board + "." + t
	if pin, isPin := boardPinOf(t); isPin {
		if st.Sim.Board.Output(pin) {
			d := st.Sim.Duty(pin)
			switch {
			case d > 0.995:
				return 1, "HIGH", true
			case d < 0.005:
				return 0, "LOW", true
			}
			return d, fmt.Sprintf("PWM %.0f%%", d*100), true
		}
		if nw != nil {
			if v, wired := nw.VoltsAt(ref); wired {
				if strings.HasPrefix(t, "A") {
					return v / 5, fmt.Sprintf("in %.2f V", v), true
				}
				w := "in LOW"
				if v > 2.5 {
					w = "in HIGH"
				}
				return v / 5, w, true
			}
		}
		return 0, "", false
	}
	if nw != nil {
		if v, wired := nw.VoltsAt(ref); wired {
			return v / 5, fmt.Sprintf("%.1f V", v), true
		}
	}
	return 0, "", false
}

// partActivity is a part's live state for its box: a line or two for it
// (a newline between the state and its detail) and how hard it is working
// (0..1, signed for a direction where it has one).
func partActivity(p elec.Part) (string, float64) {
	switch q := p.(type) {
	case *elec.Motor:
		rpm := q.RPM()
		dir := "stopped"
		switch {
		case rpm > 0.5:
			dir = "forward"
		case rpm < -0.5:
			dir = "back"
		}
		lv := 0.0
		if q.NoLoadRPM > 0 {
			lv = math.Max(-1, math.Min(1, rpm/q.NoLoadRPM))
		}
		return fmt.Sprintf("%s %.0f rpm\n%.2f A", dir, math.Abs(rpm), math.Abs(q.Current())), lv
	case *elec.Driver:
		v := q.Out()
		w := "off"
		switch {
		case v > 0.05:
			w = "forward"
		case v < -0.05:
			w = "reverse"
		}
		lv := 0.0
		if q.Supply != nil && q.Supply.Volts > 0 {
			lv = math.Max(-1, math.Min(1, v/q.Supply.Volts))
		}
		return fmt.Sprintf("%s %.2f V\n%.0f%%", w, v, math.Abs(lv)*100), lv
	case *elec.Servo:
		s := q.State()
		if q.Range > 0 {
			return s, q.Angle / q.Range
		}
		return s, 0
	case *elec.LED:
		return q.State(), q.Brightness
	case *elec.Button:
		if q.Pressed {
			return "pressed", 1
		}
		return "up", 0
	case *elec.Switch:
		return q.State(), b2f(q.On)
	case *elec.Battery:
		return q.State(), 0
	}
	if r, ok := p.(interface{ State() string }); ok {
		return r.State(), 0
	}
	return "", 0
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// schematicInk is the schematic's wires and junctions.
var schematicInk = [3]float64{0.0, 0.42, 0.2}
