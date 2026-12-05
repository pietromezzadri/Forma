package app

import (
	"forma/doc"
	"forma/geom"
	"forma/sketch"
)

// A sketch is drawn and edited where its piece is now: its own plane
// carried by the move steps after it that moved the body built from it
// (or, for a sketch on a face, the body under it). Its points stay in its
// own coordinates, so editing it changes the design exactly as before.

// plane is where the sketch is drawn and edited.
func (s *SketchItem) plane() geom.Frame {
	if s.moved {
		return s.shown
	}
	return s.S.Plane
}

// planeOf is the plane a sketch is shown on.
func (a *App) planeOf(s *sketch.Sketch) geom.Frame {
	if a.sk != nil && a.sk.item.S == s {
		return a.sk.item.plane()
	}
	for _, it := range a.doc.Sketches {
		if it.S == s {
			return it.plane()
		}
	}
	return s.Plane
}

// placeSketches works out where each sketch is shown (once a frame; a
// sketch whose place changed is rebuilt).
func (a *App) placeSketches() {
	for _, it := range a.doc.Sketches {
		if it.F == nil || it.S == nil {
			continue
		}
		x, ok := a.sketchMovedBy(it.F)
		pl := it.S.Plane
		if ok {
			pl = x.Frame(pl)
		}
		if ok != it.moved || (ok && pl != it.shown) {
			it.moved, it.shown = ok, pl
			it.dirty = true
		}
	}
}

// sketchMovedBy is how the moves after a sketch have carried its piece.
func (a *App) sketchMovedBy(sk *doc.Feature) (geom.Xform, bool) {
	d := a.doc.D
	after := false
	for _, g := range d.Features {
		if g.ID == sk.ID {
			after = true
			continue
		}
		if !after || !g.Active || g.Err != "" {
			continue
		}
		for _, p := range g.Profiles {
			if p.Sketch == sk.ID {
				if x, ok := a.movedAfter(g, bodyKey(g.ID, 0)); ok {
					return x, true
				}
				break
			}
		}
	}
	if sk.Plane != nil && sk.Plane.Feature != 0 {
		return a.movedAfter(sk, bodyKey(sk.Plane.Feature, sk.Plane.Body))
	}
	return geom.Identity, false
}
