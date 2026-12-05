package dyn

import (
	"math"

	"forma/geom"
)

// work is a step's scratch space, kept between steps.
type work struct {
	kin, kin2 []bodyKin
	qd        []float64
	M, A      *mat
	ch        chol
	rhs, tmp  []float64
	q         []float64 // generalized forces
	qd0, mean []float64
	rows      []row
	cols      []geom.Vec3
}

// row is one constraint on the rates, J·q̇ ≥ target or = target, with its
// impulse bounded: limits, friction and drives on a coordinate, a contact's
// normal and friction.
type row struct {
	j      []float64 // n
	w      []float64 // A⁻¹·jᵀ
	d      float64   // j·w
	target float64
	lo, hi float64
	lam    float64
	// friction rows: bounded by mu times the impulse of row normal
	normal int
	mu     float64
	coord  *Coord  // a coordinate's row: its reaction is noted
	sign   float64 // which way the row pushes the coordinate
	// a drive's row: its impulse is the drive's (within lo, hi) and the
	// bearing's friction (up to fric) together
	drive bool
	fric  float64
	// a couple's row: its impulse is the couple's reaction
	couple *Couple
}

// driveImpulse is the drive and friction's impulse together on a row: the
// drive's target speed if it is strong enough (friction against it when
// turning, with it when holding), else the drive at its limit and the
// friction stopping what motion is left as far as it can. v0 is the rate
// the row's other impulses leave it at.
func (r *row) driveImpulse(v0 float64) float64 {
	need := (r.target - v0) / r.d
	if r.target == 0 {
		return math.Max(r.lo-r.fric, math.Min(r.hi+r.fric, need))
	}
	d := need + math.Copysign(r.fric, r.target) // the drive's share
	if d >= r.lo && d <= r.hi {
		return need
	}
	d = math.Max(r.lo, math.Min(r.hi, d))
	v1 := v0 + r.d*d
	f := math.Max(-r.fric, math.Min(r.fric, -v1/r.d))
	return d + f
}

const (
	limitSlop  = 1e-5 // rad or m past a limit before it is pushed back
	limitBeta  = 0.3  // of the overshoot removed a step
	fdStep     = 1e-6 // s: the step the velocity-product terms are differenced over
	defaultMu  = 0.5
	defaultMuF = 0.7
)

// Step advances the mechanism by dt seconds.
func (m *Model) Step(dt float64) {
	n := m.n
	ws := &m.ws
	if n == 0 {
		m.Time += dt
		return
	}
	if ws.M == nil || ws.M.n != n {
		ws.M, ws.A = newMat(n), newMat(n)
		ws.rhs, ws.tmp = make([]float64, n), make([]float64, n)
		ws.cols = make([]geom.Vec3, n)
	}
	// drift–kick–drift (leapfrog): half a step on at the old rates, the
	// rates updated there, the other half on at the new ones — second order
	// where a plain step is first (a double pendulum keeps its energy)
	m.drift(dt / 2)
	m.kinematics(nil, nil, 0)
	qd := append([]float64(nil), m.rates()...)

	M, A, rhs := ws.M, ws.A, ws.rhs
	M.zero()
	for _, b := range m.Bodies {
		if b.Fixed || b.Mass <= 0 {
			continue
		}
		for r := 0; r < n; r++ {
			jvr, jwr := b.jv[r], b.jw[r]
			if jvr == (geom.Vec3{}) && jwr == (geom.Vec3{}) {
				continue
			}
			iwr := b.iw.mul(jwr)
			for c := r; c < n; c++ {
				v := b.Mass*jvr.Dot(b.jv[c]) + iwr.Dot(b.jw[c])
				if v == 0 {
					continue
				}
				M.add(r, c, v)
				if c != r {
					M.add(c, r, v)
				}
			}
		}
	}
	// the coordinates' own inertia; springs and dampers implicit
	copy(A.a, M.a)
	for _, j := range m.Joints {
		for k := range j.Coords {
			c := &j.Coords[k]
			i := j.base + k
			M.add(i, i, c.Armature)
			// the spring at the step's end, half a step on from here
			A.add(i, i, c.Armature+dt*(c.Damping+c.Slope)+dt*dt/2*c.Stiffness)
		}
	}
	ws.ch.factor(A)
	// the velocity terms (Coriolis, gyroscopic) taken at the step's mean
	// rates: once at the old, once more at the mean of old and new
	q0 := append(ws.qd0[:0], qd...)
	ws.qd0 = q0
	mean := append(ws.mean[:0], qd...)
	ws.mean = mean
	for pass := 0; pass < 2; pass++ {
		Q := m.forces(mean)
		for r := 0; r < n; r++ {
			s := 0.0
			for c := 0; c < n; c++ {
				s += M.at(r, c) * q0[c]
			}
			rhs[r] = s + dt*Q[r]
		}
		ws.ch.solve(rhs)
		copy(qd, rhs)
		for i := range mean {
			mean[i] = (q0[i] + qd[i]) / 2
		}
	}

	// constraints
	m.buildRows(dt, qd)
	m.solveRows(qd)
	for i := range ws.rows {
		r := &ws.rows[i]
		if r.coord != nil {
			r.coord.Reaction += r.sign * r.lam / dt
		}
		if r.couple != nil {
			r.couple.Reaction += r.couple.Sign * r.lam / dt
		}
	}
	for i := range m.lastContacts {
		c := &m.lastContacts[i]
		c.push = ws.rows[c.row].lam / dt
	}

	m.setRates(qd)
	m.drift(dt / 2)
	m.Time += dt
	m.kinematics(nil, nil, 0)
}

// drift moves the coordinates on by h at their rates.
func (m *Model) drift(h float64) {
	for _, j := range m.Joints {
		if j.Kind == Free {
			v := geom.V3(j.vel[0], j.vel[1], j.vel[2])
			w := geom.V3(j.vel[3], j.vel[4], j.vel[5])
			j.pos = j.pos.Add(v.Scale(h))
			if a := w.Len() * h; a > 0 {
				j.rot = orthonormal(j.rot.Then(geom.Rotate(geom.Vec3{}, w, a)))
			}
			continue
		}
		for k := range j.Coords {
			c := &j.Coords[k]
			c.Q += h * c.Qd
		}
	}
}

// forces is the generalized force at the given rates: gravity, the body
// forces' velocity terms (J̇·q̇ differenced over a short step, ω × Iω),
// and the coordinates' springs and forces.
func (m *Model) forces(qd []float64) []float64 {
	ws := &m.ws
	n := m.n
	if len(ws.q) != n {
		ws.q = make([]float64, n)
	}
	Q := ws.q
	for i := range Q {
		Q[i] = 0
	}
	if len(ws.kin2) != len(m.Bodies) {
		ws.kin2 = make([]bodyKin, len(m.Bodies))
	}
	m.kinematics(ws.kin2, qd, fdStep)
	for bi, b := range m.Bodies {
		if b.Fixed || b.Mass <= 0 {
			continue
		}
		k2 := &ws.kin2[bi]
		v, w := apply(b.jv, qd), apply(b.jw, qd)
		a0v := apply(k2.jv, qd).Sub(v).Scale(1 / fdStep)
		a0w := apply(k2.jw, qd).Sub(w).Scale(1 / fdStep)
		f := m.Gravity.Scale(b.Mass).Sub(a0v.Scale(b.Mass)).Add(b.F)
		t := w.Cross(b.iw.mul(w)).Neg().Sub(b.iw.mul(a0w)).Add(b.T)
		for r := 0; r < n; r++ {
			if jvr, jwr := b.jv[r], b.jw[r]; jvr != (geom.Vec3{}) || jwr != (geom.Vec3{}) {
				Q[r] += jvr.Dot(f) + jwr.Dot(t)
			}
		}
	}
	for _, j := range m.Joints {
		for k := range j.Coords {
			c := &j.Coords[k]
			Q[j.base+k] += c.Force - c.Stiffness*(c.Q-c.Rest)
		}
	}
	return Q
}

// addRow adds a constraint row; j is copied.
func (m *Model) addRow(j []float64, target, lo, hi float64, coord *Coord) int {
	ws := &m.ws
	n := m.n
	// reuse the rows' arrays from the last step
	if len(ws.rows) < cap(ws.rows) {
		ws.rows = ws.rows[:len(ws.rows)+1]
	} else {
		ws.rows = append(ws.rows, row{})
	}
	r := &ws.rows[len(ws.rows)-1]
	if cap(r.j) < n {
		r.j, r.w = make([]float64, n), make([]float64, n)
	}
	r.j, r.w = r.j[:n], r.w[:n]
	copy(r.j, j)
	copy(r.w, j)
	ws.ch.solve(r.w)
	r.d = dot(r.j, r.w)
	r.target, r.lo, r.hi, r.coord, r.normal, r.mu, r.lam = target, lo, hi, coord, -1, 0, 0
	r.drive, r.fric = false, 0
	r.couple = nil
	return len(ws.rows) - 1
}

// coordRow adds a row on one coordinate (index i).
func (m *Model) coordRow(i int, sign, target, lo, hi float64, c *Coord) {
	j := m.ws.rhs // free once the unconstrained rates are taken
	for k := range j {
		j[k] = 0
	}
	j[i] = sign
	m.ws.rows[m.addRow(j, target, lo, hi, c)].sign = sign
}

func (m *Model) buildRows(dt float64, qd []float64) {
	ws := &m.ws
	ws.rows = ws.rows[:0]
	inf := math.Inf(1)
	for _, j := range m.Joints {
		for k := range j.Coords {
			c := &j.Coords[k]
			c.Reaction = 0
			i := j.base + k
			// drive
			fric := c.Friction * dt
			if d := c.Drive; d.Mode != NoDrive {
				lim := inf
				if d.MaxForce > 0 {
					lim = d.MaxForce * dt
				}
				want := d.Target
				if d.Mode == Position {
					want = (d.Target - c.Q) / (2 * dt)
					if d.MaxSpeed > 0 {
						want = math.Max(-d.MaxSpeed, math.Min(d.MaxSpeed, want))
					}
				}
				// the drive and the bearing's friction solved together
				m.coordRow(i, 1, want, -lim, lim, c)
				r := &m.ws.rows[len(m.ws.rows)-1]
				r.drive, r.fric = true, fric
				fric = 0
			}
			// bearing friction
			if fric > 0 {
				m.coordRow(i, 1, 0, -fric, fric, c)
			}
			// limits (the coordinates stand half way through the step)
			next := c.Q + dt/2*qd[i]
			if c.HasHi && (next > c.Hi || c.Q > c.Hi) {
				m.coordRow(i, -1, limitTarget(c.Q-c.Hi, dt/2), 0, inf, c)
			}
			if c.HasLo && (next < c.Lo || c.Q < c.Lo) {
				m.coordRow(i, 1, limitTarget(c.Lo-c.Q, dt/2), 0, inf, c)
			}
		}
	}
	m.coupleRows(dt, qd)
	m.contactRows(dt, qd)
}

// limitTarget: the least rate away from a limit, given v (> 0: past it).
func limitTarget(v, dt float64) float64 {
	switch {
	case v > limitSlop:
		return limitBeta * (v - limitSlop) / dt
	case v < 0:
		return v / dt // may still close on it, but not pass it
	}
	return 0
}

// solveRows runs projected Gauss–Seidel over the rows.
func (m *Model) solveRows(qd []float64) {
	rows := m.ws.rows
	if len(rows) == 0 {
		return
	}
	for it := 0; it < m.Iters; it++ {
		for i := range rows {
			r := &rows[i]
			if r.d <= 0 {
				continue
			}
			lo, hi := r.lo, r.hi
			if r.normal >= 0 {
				l := r.mu * rows[r.normal].lam
				lo, hi = -l, l
			}
			v := dot(r.j, qd)
			var nl float64
			if r.drive {
				nl = r.driveImpulse(v - r.d*r.lam)
			} else {
				nl = math.Max(lo, math.Min(hi, r.lam+(r.target-v)/r.d))
			}
			if dl := nl - r.lam; dl != 0 {
				for k := range qd {
					qd[k] += r.w[k] * dl
				}
				r.lam = nl
			}
		}
	}
}
