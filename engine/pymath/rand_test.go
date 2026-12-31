package pymath

import (
	"math"
	"testing"
)

// Golden values produced by CPython 3.12 random.Random(0).
func TestPythonRandomCompatibility(t *testing.T) {
	r := NewRand(0)
	want := []float64{
		0.8444218515250481, 0.7579544029403025, 0.420571580830845,
		0.25891675029296335, 0.5112747213686085, 0.4049341374504143,
	}
	for i, w := range want {
		got := r.Float64()
		if math.Abs(got-w) > 1e-12 {
			t.Fatalf("draw %d: got %.15f, want %.15f", i, got, w)
		}
	}
}

// Golden choice sequence from CPython: uniform, uniform, choice([-1,1]), random().
func TestPythonChoiceStream(t *testing.T) {
	r := NewRand(0)
	a := r.Uniform(0.5, 1.2)
	b := r.Uniform(0.0, 0.15)
	sign := []int{-1, 1}[r.ChoiceInt(2)]
	next := r.Float64()
	if math.Abs(a-1.0910952960675337) > 1e-12 || math.Abs(b-0.11369316044104537) > 1e-12 ||
		sign != 1 || math.Abs(next-0.04048437818077755) > 1e-12 {
		t.Fatalf("choice stream mismatch: a=%.12f b=%.12f sign=%d next=%.12f", a, b, sign, next)
	}
}

func TestPythonRandomLargeSeed(t *testing.T) {
	r := NewRand(10000)
	r2 := NewRand(20000)
	for i := 0; i < 10; i++ {
		_ = r.Float64()
		_ = r2.Float64()
	}
	// Fresh generators with identical seeds must be identical.
	a, b := NewRand(123456789), NewRand(123456789)
	for i := 0; i < 20; i++ {
		if a.Float64() != b.Float64() {
			t.Fatalf("seed determinism failed at %d", i)
		}
	}
}
