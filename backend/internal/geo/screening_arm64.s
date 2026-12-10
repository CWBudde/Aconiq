#include "textflag.h"

// The Go assembler has no mnemonics for NEON's floating-point arithmetic, so
// those instructions are spelled as WORDs, each with the instruction it
// encodes beside it. All of them are plain multiplies, subtracts, divides,
// minimums and compares on two float64 lanes. None is a fused multiply-add
// (FMLA, FMLS): rayEdgeT rounds every product on its own, and this kernel has
// to answer with its bits.

// func nearestEdgePairs(x, y, dx, dy *float64, n int, px, py, dx1, dy1 float64) (t0, t1 float64, i0, i1 int)
//
// Runs rayEdgeT over edges 0..n-1, n even and positive, two edges per
// iteration: lane 0 takes the even edges, lane 1 the odd ones. Each lane keeps
// its nearest crossing with the strict t < best of nearestEdgeCrossingGo, so
// within a lane the lowest edge wins a tie; the caller merges the two lanes.
// A lane that crosses nothing answers (math.MaxFloat64, -1).
//
// Registers:
//   R0-R3  x, y, dx, dy, advanced 16 bytes per iteration
//   R4     edges left
//   V16    p1.X     V17  p1.Y     V18  dx1     V19  dy1
//   V20    1.0      V21  1e-12
//   V22    best t per lane         V23  its edge per lane
//   V24    this iteration's edges  V25  2 per lane
TEXT ·nearestEdgePairs(SB), NOSPLIT, $0-104
	MOVD x+0(FP), R0
	MOVD y+8(FP), R1
	MOVD dx+16(FP), R2
	MOVD dy+24(FP), R3
	MOVD n+32(FP), R4

	FMOVD px+40(FP), F16
	VDUP  V16.D[0], V16.D2
	FMOVD py+48(FP), F17
	VDUP  V17.D[0], V17.D2
	FMOVD dx1+56(FP), F18
	VDUP  V18.D[0], V18.D2
	FMOVD dy1+64(FP), F19
	VDUP  V19.D[0], V19.D2

	MOVD $0x3ff0000000000000, R5 // 1.0
	VDUP R5, V20.D2
	MOVD $0x3d719799812dea11, R5 // 1e-12
	VDUP R5, V21.D2
	MOVD $0x7fefffffffffffff, R5 // math.MaxFloat64
	VDUP R5, V22.D2
	MOVD $-1, R5
	VDUP R5, V23.D2
	MOVD $2, R5
	VDUP R5, V25.D2
	MOVD $1, R5
	VMOV ZR, V24.D[0]
	VMOV R5, V24.D[1]

loop:
	VLD1.P 16(R0), [V0.D2] // x
	VLD1.P 16(R1), [V1.D2] // y
	VLD1.P 16(R2), [V2.D2] // dx2
	VLD1.P 16(R3), [V3.D2] // dy2

	WORD $0x4ef0d404 // FSUB V4.D2, V0.D2, V16.D2    dx3 = x - p1.X
	WORD $0x4ef1d425 // FSUB V5.D2, V1.D2, V17.D2    dy3 = y - p1.Y
	WORD $0x6e63de46 // FMUL V6.D2, V18.D2, V3.D2    dx1*dy2
	WORD $0x6e62de67 // FMUL V7.D2, V19.D2, V2.D2    dy1*dx2
	WORD $0x4ee7d4c6 // FSUB V6.D2, V6.D2, V7.D2     denom
	WORD $0x6e63dc87 // FMUL V7.D2, V4.D2, V3.D2     dx3*dy2
	WORD $0x6e62dca8 // FMUL V8.D2, V5.D2, V2.D2     dy3*dx2
	WORD $0x4ee8d4e7 // FSUB V7.D2, V7.D2, V8.D2     t's numerator
	WORD $0x6e73dc88 // FMUL V8.D2, V4.D2, V19.D2    dx3*dy1
	WORD $0x6e72dca9 // FMUL V9.D2, V5.D2, V18.D2    dy3*dx1
	WORD $0x4ee9d508 // FSUB V8.D2, V8.D2, V9.D2     u's numerator
	WORD $0x6e66fce7 // FDIV V7.D2, V7.D2, V6.D2     t
	WORD $0x6e66fd08 // FDIV V8.D2, V8.D2, V6.D2     u

	WORD $0x4ee8d689 // FSUB V9.D2, V20.D2, V8.D2    1 - u
	WORD $0x6e69dd09 // FMUL V9.D2, V8.D2, V9.D2     uScore = u * (1 - u)
	WORD $0x4e69e52a // FCMEQ V10.D2, V9.D2, V9.D2   all ones unless uScore is NaN
	VAND V10.B16, V9.B16, V9.B16 // a NaN uScore becomes +0

	WORD $0x4ee7d68a // FSUB V10.D2, V20.D2, V7.D2   1 - t
	WORD $0x6e6adcea // FMUL V10.D2, V7.D2, V10.D2   tScore = t * (1 - t)
	WORD $0x4ee0f8cb // FABS V11.D2, V6.D2           |denom|
	WORD $0x4ef5d56b // FSUB V11.D2, V11.D2, V21.D2  |denom| - 1e-12

	WORD $0x4ee9f54a // FMIN V10.D2, V10.D2, V9.D2   min(tScore, uScore); FMIN propagates NaN, as Go's min does
	WORD $0x4eebf54a // FMIN V10.D2, V10.D2, V11.D2  min(..., |denom| - 1e-12)
	WORD $0x6ee0c94a // FCMGE V10.D2, V10.D2, #0     ok: the min is >= 0, false for NaN
	WORD $0x6ee7e6cb // FCMGT V11.D2, V22.D2, V7.D2  t < best, strictly, false for NaN

	VAND V11.B16, V10.B16, V10.B16 // ok && t < best
	VBIT V10.B16, V7.B16, V22.B16  // best = t where so
	VBIT V10.B16, V24.B16, V23.B16 // its edge with it
	VADD V25.D2, V24.D2, V24.D2    // the next two edges

	SUBS $2, R4, R4
	BNE  loop

	VMOV V22.D[0], R5
	MOVD R5, t0+72(FP)
	VMOV V22.D[1], R5
	MOVD R5, t1+80(FP)
	VMOV V23.D[0], R5
	MOVD R5, i0+88(FP)
	VMOV V23.D[1], R5
	MOVD R5, i1+96(FP)
	RET
