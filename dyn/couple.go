package dyn

import "math"

// coupleBeta is the share of a couple's error taken out a step.
const coupleBeta = 0.5

// coupleRows adds a row per couple: the follower's rate held to the
// driver's times the couple's slope, and its drift from Fn pulled back. The
// coordinates stand half way through the step; the rows' rates carry them
// the other half.
func (m *Model) coupleRows(dt float64, qd []float64) {
	inf := math.Inf(1)
	for _, cp := range m.Couples {
		cp.Reaction = 0
		dj, fj := m.Joints[cp.Driver.Joint], m.Joints[cp.Follower.Joint]
		id, ifo := dj.base+cp.Driver.Coord, fj.base+cp.Follower.Coord
		val, slope := cp.Fn(dj.Coords[cp.Driver.Coord].Q)
		s := cp.Sign
		e := s * (fj.Coords[cp.Follower.Coord].Q - val) // ≥ 0: clear of the cam
		j := m.ws.rhs
		for k := range j {
			j[k] = 0
		}
		j[ifo] += s
		j[id] -= s * slope
		h := dt / 2
		if !cp.OneSided {
			r := m.addRow(j, -coupleBeta*e/h, -inf, inf, nil)
			m.ws.rows[r].couple = cp
			continue
		}
		// a cam: only when the follower is on it or would come onto it
		if next := e + h*dot(j, qd); e > 0 && next > 0 {
			continue
		}
		r := m.addRow(j, limitTarget(-e, h), 0, inf, nil)
		m.ws.rows[r].couple = cp
	}
}
