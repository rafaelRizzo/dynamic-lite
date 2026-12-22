package main

import "math/bits"

// Codec GSM 06.10 (RPE-LTP) em Go, portado da libgsm 1.0: o build do Windows não usa C.
// Copyright 1992-1994 Jutta Degener e Carsten Bormann, Technische Universitaet Berlin. Uso, cópia, modificação e
// distribuição livres, mantido este aviso. Sem garantia alguma.
// Os nomes (LARc, Nc, bc, Mc, xmaxc, xMc) são os da norma. As "words" de 16 bits ficam em int e são
// truncadas ou saturadas onde a biblioteca original faz o mesmo.

type gsmState struct {
	dp    [280]int // resíduo reconstruído
	e     [50]int
	z1    int
	z2    int
	mp    int
	u     [8]int
	larpp [2][8]int
	j     int
	nrp   int
	v     [9]int
	msr   int
}

// gsmParams são os 76 parâmetros de um quadro: 8 LAR e 4 subquadros de [Nc, bc, Mc, xmax, 13 x xMc].
type gsmParams [76]int

var gsmWidths = func() (w gsmParams) {
	copy(w[:], []int{6, 6, 5, 5, 4, 4, 3, 3})
	for sub := range 4 {
		at := 8 + sub*17
		copy(w[at:], []int{7, 2, 2, 6})
		for i := 4; i < 17; i++ {
			w[at+i] = 3
		}
	}
	return
}()

var (
	gsmDLB   = [4]int{6554, 16384, 26214, 32767}
	gsmQLB   = [4]int{3277, 11469, 21299, 32767}
	gsmNRFAC = [8]int{29128, 26215, 23832, 21846, 20165, 18725, 17476, 16384}
	gsmFAC   = [8]int{18431, 20479, 22527, 24575, 26623, 28671, 30719, 32767}
)

func newGSM() *gsmState { return &gsmState{nrp: 40} }

func sat(v int) int      { return min(max(v, -32768), 32767) }
func word(v int) int     { return int(int16(v)) }
func multR(a, b int) int { return (a*b + 16384) >> 15 }
func mult(a, b int) int  { return (a * b) >> 15 }
func gsmNorm(a int) int {
	if a < 0 {
		if a <= -1073741824 {
			return 0
		}
		a = ^a
	}
	return bits.LeadingZeros32(uint32(a)) - 1
}

func gsmAbs(a int) int {
	if a == -32768 {
		return 32767
	}
	return max(a, -a)
}

// ---------- Codificação ----------

func (s *gsmState) preprocess(in []int16, so *[160]int) {
	for k := range so {
		scaled := (int(in[k]) >> 3) << 2
		s1 := scaled - s.z1
		s.z1 = scaled
		msp := s.z2 >> 15
		lsp := s.z2 - msp<<15
		ls2 := s1<<15 + multR(lsp, 32735)
		s.z2 = min(max(msp*32735+ls2, -1<<31), 1<<31-1)
		rounded := min(max(s.z2+16384, -1<<31), 1<<31-1)
		emphasis := multR(s.mp, -28180)
		s.mp = word(rounded >> 15)
		so[k] = sat(s.mp + emphasis)
	}
}

// lpc devolve os LARc do quadro; como na original, reescala as amostras no lugar.
func lpc(so *[160]int) (larc [8]int) {
	smax := 0
	for _, v := range so {
		smax = max(smax, gsmAbs(v))
	}
	scal := 0
	if smax != 0 {
		scal = 4 - gsmNorm(smax<<16)
	}
	if scal > 0 {
		for k := range so {
			so[k] = multR(so[k], 16384>>(scal-1))
		}
	}
	var acf [9]int
	for i := range so {
		for k := 0; k <= min(i, 8); k++ {
			acf[k] += so[i] * so[i-k]
		}
	}
	for k := range acf {
		acf[k] <<= 1
	}
	if scal > 0 {
		for k := range so {
			so[k] = word(so[k] << scal)
		}
	}

	r := reflection(acf)
	for i, v := range r { // razões log-área
		t := gsmAbs(v)
		switch {
		case t < 22118:
			t >>= 1
		case t < 31130:
			t -= 11059
		default:
			t = (t - 26112) << 2
		}
		if v < 0 {
			t = -t
		}
		r[i] = t
	}

	quant := [8][4]int{{20480, 0, 31, -32}, {20480, 0, 31, -32}, {20480, 2048, 15, -16}, {20480, -2560, 15, -16},
		{13964, 94, 7, -8}, {15360, -1792, 7, -8}, {8534, -341, 3, -4}, {9036, -1144, 3, -4}}
	for i, q := range quant {
		t := sat(sat(sat(mult(q[0], r[i])+q[1])+256)) >> 9
		larc[i] = min(max(t, q[3]), q[2]) - q[3]
	}
	return larc
}

func reflection(lacf [9]int) (r [8]int) {
	if lacf[0] == 0 {
		return
	}
	shift := gsmNorm(lacf[0])
	var acf, p, k [9]int
	for i := range acf {
		acf[i] = word((lacf[i] << shift) >> 16)
	}
	p, k = acf, acf
	for n := 1; n <= 8; n++ {
		t := gsmAbs(p[1])
		if p[0] < t {
			return
		}
		v := gsmDiv(t, p[0])
		if p[1] > 0 {
			v = -v
		}
		r[n-1] = v
		if n == 8 {
			return
		}
		p[0] = sat(p[0] + multR(p[1], v))
		for m := 1; m <= 8-n; m++ {
			a := sat(p[m+1] + multR(k[m], v))
			k[m] = sat(k[m] + multR(p[m+1], v))
			p[m] = a
		}
	}
	return
}

func gsmDiv(num, den int) (div int) {
	if num == 0 {
		return 0
	}
	for range 15 {
		div <<= 1
		num <<= 1
		if num >= den {
			num -= den
			div++
		}
	}
	return word(div)
}

// shortTerm interpola os coeficientes entre o quadro anterior e o atual e filtra os quatro trechos.
func (s *gsmState) shortTerm(larc [8]int, filter func(rp *[8]int, from, to int)) {
	cur := &s.larpp[s.j]
	s.j ^= 1
	prev := &s.larpp[s.j]

	decode := [8][3]int{{0, -32, 13107}, {0, -32, 13107}, {4096, -16, 13107}, {-5120, -16, 13107},
		{188, -8, 19223}, {-3584, -8, 17476}, {-682, -4, 31454}, {-2288, -4, 29708}}
	for i, d := range decode {
		t := word(sat(larc[i]+d[1]) << 10)
		t = multR(d[2], sat(t-d[0]))
		cur[i] = sat(t + t)
	}

	for stage, span := range [4][2]int{{0, 13}, {13, 27}, {27, 40}, {40, 160}} {
		var rp [8]int
		for i := range rp {
			a, b := prev[i], cur[i]
			switch stage {
			case 0:
				rp[i] = sat(sat(a>>2+b>>2) + a>>1)
			case 1:
				rp[i] = sat(a>>1 + b>>1)
			case 2:
				rp[i] = sat(sat(a>>2+b>>2) + b>>1)
			default:
				rp[i] = b
			}
		}
		for i, v := range rp {
			t := gsmAbs(v)
			switch {
			case t < 11059:
				t <<= 1
			case t < 20070:
				t += 11059
			default:
				t = sat(t>>2 + 26112)
			}
			if v < 0 {
				t = -t
			}
			rp[i] = word(t)
		}
		filter(&rp, span[0], span[1])
	}
}

func (s *gsmState) analysis(larc [8]int, so *[160]int) {
	s.shortTerm(larc, func(rp *[8]int, from, to int) {
		for n := from; n < to; n++ {
			di, sav := so[n], so[n]
			for i := range 8 {
				ui := s.u[i]
				s.u[i] = sav
				sav = sat(ui + multR(rp[i], di))
				di = sat(di + multR(rp[i], ui))
			}
			so[n] = di
		}
	})
}

// longTerm acha o atraso (Nc) e o ganho (bc) e deixa em s.e o resíduo e em dpp a previsão.
func (s *gsmState) longTerm(d []int, at int, dpp *[40]int) (nc, bc int) {
	dmax := 0
	for _, v := range d {
		dmax = max(dmax, gsmAbs(v))
	}
	norm := 0
	if dmax != 0 {
		norm = gsmNorm(dmax << 16)
	}
	scal := 0
	if norm <= 6 {
		scal = 6 - norm
	}
	var wt [40]int
	for k := range wt {
		wt[k] = d[k] >> scal
	}
	lmax := 0
	nc = 40
	for lambda := 40; lambda <= 120; lambda++ {
		sum := 0
		for k := range wt {
			sum += wt[k] * s.dp[at+k-lambda]
		}
		if sum > lmax {
			nc, lmax = lambda, sum
		}
	}
	lmax = (lmax << 1) >> (6 - scal)
	power := 0
	for k := range 40 {
		t := s.dp[at+k-nc] >> 3
		power += t * t
	}
	power <<= 1
	switch {
	case lmax <= 0:
		bc = 0
	case lmax >= power:
		bc = 3
	default:
		n := gsmNorm(power)
		r, q := word((lmax<<n)>>16), word((power<<n)>>16)
		for bc = 0; bc <= 2; bc++ {
			if r <= mult(q, gsmDLB[bc]) {
				break
			}
		}
	}
	for k := range 40 {
		dpp[k] = multR(gsmQLB[bc], s.dp[at+k-nc])
		s.e[5+k] = sat(d[k] - dpp[k])
	}
	return nc, bc
}

func expMant(xmaxc int) (exp, mant int) {
	if xmaxc > 15 {
		exp = xmaxc>>3 - 1
	}
	mant = xmaxc - exp<<3
	if mant == 0 {
		return -4, 7
	}
	for mant <= 7 {
		mant = mant<<1 | 1
		exp--
	}
	return exp, mant - 8
}

// rpeInverse desfaz a quantização dos 13 pulsos e os põe na grade Mc dos 40 amostras de erp.
func rpeInverse(xmc []int, xmaxc, mc int, erp []int) {
	exp, mant := expMant(xmaxc)
	shift := sat(6 - exp)
	round := 0
	if n := shift - 1; n >= 0 && n < 16 {
		round = word(1 << n)
	}
	clear(erp[:40])
	for i, x := range xmc[:13] {
		t := multR(gsmFAC[mant], word((x<<1-7)<<12))
		erp[mc+3*i] = sat(t+round) >> shift
	}
}

// rpe quantiza o resíduo de s.e e o substitui pela versão reconstruída.
func (s *gsmState) rpe(xmc []int) (xmaxc, mc int) {
	var x [40]int
	for k := range x {
		e := s.e[k:]
		sum := 4096 + e[0]*-134 + e[1]*-374 + e[3]*2054 + e[4]*5741 + e[5]*8192 +
			e[6]*5741 + e[7]*2054 + e[9]*-374 + e[10]*-134
		x[k] = sat(sum >> 13)
	}
	best := 0
	for m := range 4 {
		energy := 0
		for i := range 13 {
			t := x[m+3*i] >> 2
			energy += t * t
		}
		if energy<<1 > best {
			mc, best = m, energy<<1
		}
	}
	var xm [13]int
	xmax := 0
	for i := range xm {
		xm[i] = x[mc+3*i]
		xmax = max(xmax, gsmAbs(xm[i]))
	}
	exp := 0
	for t, i := xmax>>9, 0; i <= 5 && t > 0; i++ {
		t >>= 1
		exp++
	}
	xmaxc = sat(xmax>>(exp+5) + exp<<3)
	e, mant := expMant(xmaxc)
	for i, v := range xm {
		xmc[i] = mult(word(v<<(6-e)), gsmNRFAC[mant])>>12 + 4
	}
	rpeInverse(xmc, xmaxc, mc, s.e[5:45])
	return xmaxc, mc
}

// encode transforma 160 amostras nos parâmetros de um quadro.
func (s *gsmState) encode(samples []int16) (p gsmParams) {
	var so [160]int
	s.preprocess(samples, &so)
	larc := lpc(&so)
	copy(p[:8], larc[:])
	s.analysis(larc, &so)
	for sub := range 4 {
		at := 120 + sub*40
		q := p[8+sub*17:]
		var dpp [40]int
		q[0], q[1] = s.longTerm(so[sub*40:sub*40+40], at, &dpp)
		q[3], q[2] = s.rpe(q[4:17])
		for i := range 40 {
			s.dp[at+i] = sat(s.e[5+i] + dpp[i])
		}
	}
	copy(s.dp[:120], s.dp[160:])
	return p
}

// ---------- Decodificação ----------

func (s *gsmState) decode(p gsmParams, out []int16) {
	var wt [160]int
	for sub := range 4 {
		q := p[8+sub*17:]
		var erp [40]int
		rpeInverse(q[4:17], q[3], q[2], erp[:])
		if q[0] >= 40 && q[0] <= 120 {
			s.nrp = q[0]
		}
		gain := gsmQLB[q[1]]
		for k := range 40 {
			s.dp[120+k] = sat(erp[k] + multR(gain, s.dp[120+k-s.nrp]))
			wt[sub*40+k] = s.dp[120+k]
		}
		copy(s.dp[:120], s.dp[40:160])
	}
	var larc [8]int
	copy(larc[:], p[:8])
	s.shortTerm(larc, func(rp *[8]int, from, to int) {
		for n := from; n < to; n++ {
			sri := wt[n]
			for i := 7; i >= 0; i-- {
				a, b := rp[i], s.v[i]
				t := 32767
				if a != -32768 || b != -32768 {
					t = word((a*b + 16384) >> 15)
				}
				sri = sat(sri - t)
				t = 32767
				if a != -32768 || sri != -32768 {
					t = word((a*sri + 16384) >> 15)
				}
				s.v[i+1] = sat(s.v[i] + t)
			}
			s.v[0] = sri
			wt[n] = sri
		}
	})
	for k, v := range wt { // de-ênfase e volta à escala
		s.msr = sat(v + multR(s.msr, 28180))
		out[k] = int16(sat(s.msr+s.msr) & 0xFFF8)
	}
}

// ---------- Quadros ----------

// Quadro cru: 33 bytes, assinatura 0xD e parâmetros do bit mais significativo pro menos.
// WAV49: 65 bytes com os parâmetros de dois quadros, do bit menos significativo pro mais.

func gsmPackRaw(p gsmParams) (frame [33]byte) {
	frame[0] = 0xD0
	bit := 4
	for i, v := range p {
		for k := gsmWidths[i] - 1; k >= 0; k-- {
			frame[bit/8] |= byte(v>>k&1) << (7 - bit%8)
			bit++
		}
	}
	return frame
}

func gsmUnpackRaw(frame []byte) (p gsmParams) {
	bit := 4
	for i := range p {
		for range gsmWidths[i] {
			p[i] = p[i]<<1 | int(frame[bit/8]>>(7-bit%8)&1)
			bit++
		}
	}
	return p
}

func gsmPackWAV49(a, b gsmParams) (block [65]byte) {
	bit := 0
	for _, p := range [2]gsmParams{a, b} {
		for i, v := range p {
			for k := range gsmWidths[i] {
				block[bit/8] |= byte(v>>k&1) << (bit % 8)
				bit++
			}
		}
	}
	return block
}

func gsmUnpackWAV49(block []byte) (out [2]gsmParams) {
	bit := 0
	for f := range out {
		for i := range out[f] {
			for k := range gsmWidths[i] {
				out[f][i] |= int(block[bit/8]>>(bit%8)&1) << k
				bit++
			}
		}
	}
	return out
}

// decodeGSM: quadros crus (33 bytes) ou WAV49 (65 bytes a cada 2 quadros).
func decodeGSM(data []byte, wav49 bool) []int16 {
	s := newGSM()
	var out []int16
	var frame [160]int16
	decode := func(p gsmParams) {
		s.decode(p, frame[:])
		out = append(out, frame[:]...)
	}
	if !wav49 {
		for at := 0; at+33 <= len(data); at += 33 {
			if data[at]>>4 == 0xD { // sem a assinatura o quadro é lixo: a libgsm também recusa
				decode(gsmUnpackRaw(data[at:]))
			}
		}
		return out
	}
	for at := 0; at+65 <= len(data); at += 65 {
		for _, p := range gsmUnpackWAV49(data[at:]) {
			decode(p)
		}
	}
	return out
}

func encodeGSM(samples []int16, wav49 bool) []byte {
	s := newGSM()
	step := 160
	if wav49 {
		step = 320
	}
	out := []byte{}
	for at := 0; at < len(samples); at += step {
		block := make([]int16, step) // o resto do último bloco fica em silêncio
		copy(block, samples[at:])
		if wav49 {
			packed := gsmPackWAV49(s.encode(block[:160]), s.encode(block[160:]))
			out = append(out, packed[:]...)
		} else {
			packed := gsmPackRaw(s.encode(block))
			out = append(out, packed[:]...)
		}
	}
	return out
}
