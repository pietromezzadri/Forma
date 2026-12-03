package dyn

import "forma/geom"

// Wheel makes a revolute joint's child a wheel rolling on the floor: it
// touches it at one point, the bottom of its tyre's circle, with the tyre's
// grip. That rolls true where points on a round skin would bump.
type Wheel struct {
	Center geom.Vec3 // the tyre's middle, on the joint's axis (start frame)
	Radius float64   // m
	Grip   float64   // friction coefficient (0.9 if 0)
}

// wheelContacts are the wheels' contacts with the floor.
func (m *Model) wheelContacts() []contact {
	if !m.HasFloor {
		return nil
	}
	var out []contact
	for _, j := range m.Joints {
		w := j.Wheel
		if w == nil || j.Kind != Revolute {
			continue
		}
		px := geom.Identity
		if j.Parent >= 0 {
			px = m.Bodies[j.Parent].X
		}
		c := m.Bodies[j.Child]
		u := px.Dir(j.Axis).Norm()
		down := geom.ZAxis.Neg()
		d := down.Sub(u.Scale(u.Dot(down)))
		if d.Len() < 1e-6 {
			continue // standing on its axis: it isn't rolling on anything
		}
		p := c.X.Pt(w.Center).Add(d.Norm().Scale(w.Radius))
		depth := m.FloorZ - p.Z
		if depth < -contactMargin {
			continue
		}
		mu := w.Grip
		if mu == 0 {
			mu = 0.9
		}
		out = append(out, contact{a: j.Child, b: -1, p: p, n: geom.ZAxis, depth: depth, mu: mu})
	}
	return out
}
