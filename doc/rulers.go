package doc

import "forma/geom"

// Ruler is a distance measured between two points of the view and kept on
// show. Its ends are where they were put: they don't follow the model when
// it changes.
type Ruler struct {
	ID int        `json:"id"`
	A  [3]float64 `json:"a"`
	B  [3]float64 `json:"b"`
}

func (r *Ruler) Ends() (geom.Vec3, geom.Vec3) {
	return geom.V3(r.A[0], r.A[1], r.A[2]), geom.V3(r.B[0], r.B[1], r.B[2])
}

// Length is the distance between its ends.
func (r *Ruler) Length() float64 {
	a, b := r.Ends()
	return a.Dist(b)
}

// AddRuler keeps a distance from a to b on show.
func (d *Document) AddRuler(a, b geom.Vec3) *Ruler {
	r := &Ruler{ID: d.id(), A: [3]float64{a.X, a.Y, a.Z}, B: [3]float64{b.X, b.Y, b.Z}}
	d.Rulers = append(d.Rulers, r)
	return r
}

// Ruler finds one by ID.
func (d *Document) Ruler(id int) *Ruler {
	for _, r := range d.Rulers {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// RemoveRuler takes one away (all of them with id 0).
func (d *Document) RemoveRuler(id int) {
	if id == 0 {
		d.Rulers = nil
		return
	}
	for i, r := range d.Rulers {
		if r.ID == id {
			d.Rulers = append(d.Rulers[:i], d.Rulers[i+1:]...)
			return
		}
	}
}
