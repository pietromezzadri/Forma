package dyn

import (
	"math"

	"forma/geom"
)

// bodyKin is where a body is and how its COM's velocity and its angular
// velocity follow from the coordinates' rates: v = Σ jv·q̇, ω = Σ jw·q̇.
type bodyKin struct {
	X      geom.Xform
	C      geom.Vec3
	jv, jw []geom.Vec3
}

// kinematics poses the bodies (into Bodies, or into out when given) at the
// coordinates moved on by h·dq (a velocity vector; nil: as they are).
func (m *Model) kinematics(out []bodyKin, dq []float64, h float64) {
	n := m.n
	into := out
	if into == nil {
		if len(m.ws.kin) != len(m.Bodies) {
			m.ws.kin = make([]bodyKin, len(m.Bodies))
		}
		into = m.ws.kin
	}
	for i, b := range m.Bodies {
		k := &into[i]
		if len(k.jv) != n {
			k.jv, k.jw = make([]geom.Vec3, n), make([]geom.Vec3, n)
		} else {
			for c := range k.jv {
				k.jv[c], k.jw[c] = geom.Vec3{}, geom.Vec3{}
			}
		}
		if b.Fixed || b.joint < 0 {
			k.X, k.C = geom.Identity, b.COM
		}
	}
	at := func(base, i int) float64 {
		if dq == nil {
			return 0
		}
		return h * dq[base+i]
	}
	for _, ji := range m.order {
		j := m.Joints[ji]
		c := &into[j.Child]
		cb := m.Bodies[j.Child]
		px, pc := geom.Identity, geom.Vec3{}
		var pk *bodyKin
		if j.Parent >= 0 {
			pk = &into[j.Parent]
			px, pc = pk.X, pk.C
		}
		switch j.Kind {
		case Rigid:
			c.X = px
		case Free:
			pos := j.pos.Add(geom.V3(at(j.base, 0), at(j.base, 1), at(j.base, 2)))
			r := j.rot
			if dq != nil {
				w := geom.V3(dq[j.base+3], dq[j.base+4], dq[j.base+5])
				if a := w.Len() * h; a > 0 {
					r = r.Then(geom.Rotate(geom.Vec3{}, w, a))
				}
			}
			c.X = geom.Translate(cb.COM.Neg()).Then(r).Then(geom.Translate(pos))
		default:
			th, d := 0.0, 0.0
			switch j.Kind {
			case Revolute:
				th = j.Coords[0].Q - j.Q0[0] + at(j.base, 0)
			case Slider:
				d = j.Coords[0].Q - j.Q0[0] + at(j.base, 0)
			case Cylindrical:
				th = j.Coords[0].Q - j.Q0[0] + at(j.base, 0)
				d = j.Coords[1].Q - j.Q0[1] + at(j.base, 1)
			}
			mo := geom.Rotate(j.Origin, j.Axis, th).Then(geom.Translate(j.Axis.Scale(d)))
			c.X = mo.Then(px)
		}
		c.C = c.X.Pt(cb.COM)
		// the parent's motion carried to the child's COM
		if pk != nil {
			r := c.C.Sub(pc)
			for col := 0; col < n; col++ {
				c.jw[col] = pk.jw[col]
				c.jv[col] = pk.jv[col].Add(pk.jw[col].Cross(r))
			}
		}
		// and the joint's own
		u, o := px.Dir(j.Axis), px.Pt(j.Origin)
		switch j.Kind {
		case Revolute:
			c.jw[j.base] = c.jw[j.base].Add(u)
			c.jv[j.base] = c.jv[j.base].Add(u.Cross(c.C.Sub(o)))
		case Slider:
			c.jv[j.base] = c.jv[j.base].Add(u)
		case Cylindrical:
			c.jw[j.base] = c.jw[j.base].Add(u)
			c.jv[j.base] = c.jv[j.base].Add(u.Cross(c.C.Sub(o)))
			c.jv[j.base+1] = c.jv[j.base+1].Add(u)
		case Free:
			for i := 0; i < 3; i++ {
				c.jv[j.base+i] = axis(i)
				c.jw[j.base+3+i] = axis(i)
			}
		}
	}
	if out != nil {
		return
	}
	qd := m.rates()
	for i, b := range m.Bodies {
		k := &into[i]
		b.X, b.C, b.jv, b.jw = k.X, k.C, k.jv, k.jw
		b.iw = conj(rot(k.X), b.I)
		b.V, b.W = apply(k.jv, qd), apply(k.jw, qd)
	}
}

// apply is Σ j[c]·q̇[c].
func apply(j []geom.Vec3, qd []float64) geom.Vec3 {
	var s geom.Vec3
	for c, v := range j {
		if q := qd[c]; q != 0 {
			s = s.Add(v.Scale(q))
		}
	}
	return s
}

// rates are the coordinates' rates as one velocity vector.
func (m *Model) rates() []float64 {
	if len(m.ws.qd) != m.n {
		m.ws.qd = make([]float64, m.n)
	}
	qd := m.ws.qd
	for _, j := range m.Joints {
		if j.Kind == Free {
			copy(qd[j.base:j.base+6], j.vel[:])
			continue
		}
		for k := range j.Coords {
			qd[j.base+k] = j.Coords[k].Qd
		}
	}
	return qd
}

// setRates puts a velocity vector back into the joints.
func (m *Model) setRates(qd []float64) {
	for _, j := range m.Joints {
		if j.Kind == Free {
			copy(j.vel[:], qd[j.base:j.base+6])
			continue
		}
		for k := range j.Coords {
			j.Coords[k].Qd = qd[j.base+k]
		}
	}
}

// pointJacobian is how a point fixed in a body moves with the rates:
// v(p) = Σ col·q̇, into out (length n).
func (b *Body) pointJacobian(p geom.Vec3, out []geom.Vec3) {
	r := p.Sub(b.C)
	for c := range out {
		out[c] = b.jv[c].Add(b.jw[c].Cross(r))
	}
}

// PointVelocity is the velocity of a point fixed in the body.
func (b *Body) PointVelocity(p geom.Vec3) geom.Vec3 { return b.V.Add(b.W.Cross(p.Sub(b.C))) }

// orthonormal squares up a rotation that integration has let drift.
func orthonormal(x geom.Xform) geom.Xform {
	a := x.R[0].Norm()
	b := x.R[1].Sub(a.Scale(a.Dot(x.R[1]))).Norm()
	c := a.Cross(b)
	if math.IsNaN(c.X) {
		return geom.Identity
	}
	return geom.Xform{R: [3]geom.Vec3{a, b, c}, T: x.T}
}
