// Package pymath reproduces Python's random.Random (MT19937) semantics.
// The Python pipeline derives every per-character random quantity from
// random.Random(line_idx*10000 + refresh_seed*10000), so using Go's math/rand
// would silently produce different glyph spacing/offsets on the same input.
package pymath

import (
	"math"
	"math/bits"
)

const (
	n      = 624
	m      = 397
	matrix = 0x9908B0DF
	uMask  = 0x80000000
	lMask  = 0x7FFFFFFF
)

// Rand is a Python random.Random-compatible MT19937 generator.
// It is not safe for concurrent use; each layout call owns its own instance.
type Rand struct {
	mt     [n]uint32
	index  int
	hasGauss bool
	gaussNext float64
}

// NewRand creates a generator seeded with a non-negative integer, matching
// Python's random.Random(int).
func NewRand(seed int64) *Rand {
	r := &Rand{}
	if seed < 0 {
		seed = -seed
	}
	key := []uint32{uint32(seed)}
	if seed > 0xFFFFFFFF {
		key = nil
		for s := seed; s > 0; s >>= 32 {
			key = append(key, uint32(s))
		}
	}
	r.initByArray(key)
	return r
}

func (r *Rand) initGenrand(s uint32) {
	r.mt[0] = s
	for i := 1; i < n; i++ {
		r.mt[i] = 1812433253*(r.mt[i-1]^(r.mt[i-1]>>30)) + uint32(i)
	}
	r.index = n
}

func (r *Rand) initByArray(key []uint32) {
	r.initGenrand(19650218)
	i, j := 1, 0
	k := n
	if len(key) > k {
		k = len(key)
	}
	for ; k > 0; k-- {
		r.mt[i] = (r.mt[i] ^ ((r.mt[i-1] ^ (r.mt[i-1] >> 30)) * 1664525)) + key[j] + uint32(j)
		i++
		j++
		if i >= n {
			r.mt[0] = r.mt[n-1]
			i = 1
		}
		if j >= len(key) {
			j = 0
		}
	}
	for k = n - 1; k > 0; k-- {
		r.mt[i] = (r.mt[i] ^ ((r.mt[i-1] ^ (r.mt[i-1] >> 30)) * 1566083941)) - uint32(i)
		i++
		if i >= n {
			r.mt[0] = r.mt[n-1]
			i = 1
		}
	}
	r.mt[0] = 0x80000000
	r.index = n
}

func (r *Rand) genrandInt32() uint32 {
	if r.index >= n {
		for i := 0; i < n-m; i++ {
			y := (r.mt[i] & uMask) | (r.mt[i+1] & lMask)
			r.mt[i] = r.mt[i+m] ^ (y >> 1)
			if y&1 != 0 {
				r.mt[i] ^= matrix
			}
		}
		for i := n - m; i < n-1; i++ {
			y := (r.mt[i] & uMask) | (r.mt[i+1] & lMask)
			r.mt[i] = r.mt[i+(m-n)] ^ (y >> 1)
			if y&1 != 0 {
				r.mt[i] ^= matrix
			}
		}
		y := (r.mt[n-1] & uMask) | (r.mt[0] & lMask)
		r.mt[n-1] = r.mt[m-1] ^ (y >> 1)
		if y&1 != 0 {
			r.mt[n-1] ^= matrix
		}
		r.index = 0
	}
	y := r.mt[r.index]
	r.index++
	y ^= y >> 11
	y ^= (y << 7) & 0x9D2C5680
	y ^= (y << 15) & 0xEFC60000
	y ^= y >> 18
	return y
}

// Float64 returns the next random float in [0.0, 1.0), identical to Python's random().
func (r *Rand) Float64() float64 {
	a := float64(r.genrandInt32() >> 5)
	b := float64(r.genrandInt32() >> 6)
	return (a*67108864.0 + b) / 9007199254740992.0
}

// Uniform matches Python's random.uniform(a, b).
func (r *Rand) Uniform(a, b float64) float64 {
	return a + (b-a)*r.Float64()
}

// getrandBits reproduces CPython's Random.getrandbits(k) for k <= 32.
func (r *Rand) getrandBits(k uint) uint32 {
	return r.genrandInt32() >> (32 - k)
}

// ChoiceInt matches Python's rng.choice(seq), which uses _randbelow(n)
// backed by getrandbits — NOT int(random()*n). That distinction matters:
// the two consume different numbers of MT words and shift the whole line's RNG.
func (r *Rand) ChoiceInt(n int) int {
	if n <= 1 {
		return 0
	}
	k := uint(bits.Len(uint(n)))
	for {
		v := int(r.getrandBits(k))
		if v < n {
			return v
		}
	}
}

// Sign matches Python's rng.choice([-1, 1]).
func (r *Rand) Sign() float64 {
	if r.ChoiceInt(2) == 0 {
		return -1
	}
	return 1
}

// Normal matches Python's random.gauss(mu, sigma) (Box-Muller with cached value).
func (r *Rand) Normal(mu, sigma float64) float64 {
	if !r.hasGauss {
		u1 := r.Float64()
		for u1 <= math.SmallestNonzeroFloat64 {
			u1 = r.Float64()
		}
		u2 := r.Float64()
		r.gaussNext = math.Sqrt(-2.0*math.Log(u1)) * math.Sin(2.0*math.Pi*u2)
		r.hasGauss = true
	}
	r.hasGauss = false
	return mu + sigma*r.gaussNext
}
