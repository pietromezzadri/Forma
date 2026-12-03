package dyn

import (
	"math"

	"forma/geom"
)

// Small dense linear algebra: the mechanisms here have tens of degrees of
// freedom, so the mass matrix is built and factored whole each step.

// mat is a dense n×n matrix, row-major.
type mat struct {
	n int
	a []float64
}

func newMat(n int) *mat { return &mat{n: n, a: make([]float64, n*n)} }

func (m *mat) at(i, j int) float64     { return m.a[i*m.n+j] }
func (m *mat) add(i, j int, v float64) { m.a[i*m.n+j] += v }

func (m *mat) zero() {
	for i := range m.a {
		m.a[i] = 0
	}
}

// chol is a Cholesky factor L (A = L·Lᵀ), kept in the lower triangle.
type chol struct {
	n int
	l []float64
}

// factor factors a symmetric positive definite matrix. A pivot that comes
// out too small (a degree of freedom with no inertia: a massless link) is
// given a little, so the step still solves.
func (c *chol) factor(m *mat) {
	n := m.n
	if c.n != n || len(c.l) != n*n {
		c.n, c.l = n, make([]float64, n*n)
	}
	l := c.l
	copy(l, m.a)
	scale := 0.0
	for i := 0; i < n; i++ {
		scale = math.Max(scale, math.Abs(m.at(i, i)))
	}
	floor := math.Max(scale*1e-12, 1e-18)
	for j := 0; j < n; j++ {
		d := l[j*n+j]
		for k := 0; k < j; k++ {
			d -= l[j*n+k] * l[j*n+k]
		}
		if d < floor {
			d = floor
		}
		d = math.Sqrt(d)
		l[j*n+j] = d
		for i := j + 1; i < n; i++ {
			s := l[i*n+j]
			for k := 0; k < j; k++ {
				s -= l[i*n+k] * l[j*n+k]
			}
			l[i*n+j] = s / d
		}
		for i := 0; i < j; i++ {
			l[i*n+j] = 0
		}
	}
}

// solve solves A·x = b in place (b becomes x).
func (c *chol) solve(b []float64) {
	n, l := c.n, c.l
	for i := 0; i < n; i++ {
		s := b[i]
		for k := 0; k < i; k++ {
			s -= l[i*n+k] * b[k]
		}
		b[i] = s / l[i*n+i]
	}
	for i := n - 1; i >= 0; i-- {
		s := b[i]
		for k := i + 1; k < n; k++ {
			s -= l[k*n+i] * b[k]
		}
		b[i] = s / l[i*n+i]
	}
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// Mat3 is a 3×3 matrix, row-major (an inertia tensor).
type Mat3 [3][3]float64

func (m Mat3) mul(v geom.Vec3) geom.Vec3 {
	return geom.Vec3{
		X: m[0][0]*v.X + m[0][1]*v.Y + m[0][2]*v.Z,
		Y: m[1][0]*v.X + m[1][1]*v.Y + m[1][2]*v.Z,
		Z: m[2][0]*v.X + m[2][1]*v.Y + m[2][2]*v.Z,
	}
}

// rot is the rotation part of a transform as a matrix (its columns are
// the transform's).
func rot(x geom.Xform) Mat3 {
	var m Mat3
	for j := 0; j < 3; j++ {
		c := x.R[j]
		m[0][j], m[1][j], m[2][j] = c.X, c.Y, c.Z
	}
	return m
}

// conj is R·m·Rᵀ: a tensor turned by R.
func conj(r, m Mat3) Mat3 {
	var t, out Mat3
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				t[i][j] += r[i][k] * m[k][j]
			}
		}
	}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				out[i][j] += t[i][k] * r[j][k]
			}
		}
	}
	return out
}

func comp(v geom.Vec3, i int) float64 {
	switch i {
	case 0:
		return v.X
	case 1:
		return v.Y
	}
	return v.Z
}

func axis(i int) geom.Vec3 {
	switch i {
	case 0:
		return geom.XAxis
	case 1:
		return geom.YAxis
	}
	return geom.ZAxis
}
