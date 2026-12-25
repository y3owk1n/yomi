#include "textflag.h"

// func pointwise4x16(wt, in, out *float32, b *[4]float32, cin, n, relu int)
TEXT ·pointwise4x16(SB), NOSPLIT, $0-56
	MOVQ wt+0(FP), SI
	MOVQ in+8(FP), DI
	MOVQ out+16(FP), DX
	MOVQ b+24(FP), BX
	MOVQ cin+32(FP), CX
	MOVQ n+40(FP), R8
	MOVQ relu+48(FP), R10
	SHLQ $2, R8 // a row of in or out, in bytes
	VBROADCASTSS (BX), Y0
	VMOVUPS Y0, Y1
	VBROADCASTSS 4(BX), Y2
	VMOVUPS Y2, Y3
	VBROADCASTSS 8(BX), Y4
	VMOVUPS Y4, Y5
	VBROADCASTSS 12(BX), Y6
	VMOVUPS Y6, Y7
	VXORPS Y11, Y11, Y11

loopC:
	VMOVUPS      (DI), Y8
	VMOVUPS      32(DI), Y9
	ADDQ         R8, DI
	VBROADCASTSS (SI), Y10
	VFMADD231PS  Y10, Y8, Y0
	VFMADD231PS  Y10, Y9, Y1
	VBROADCASTSS 4(SI), Y10
	VFMADD231PS  Y10, Y8, Y2
	VFMADD231PS  Y10, Y9, Y3
	VBROADCASTSS 8(SI), Y10
	VFMADD231PS  Y10, Y8, Y4
	VFMADD231PS  Y10, Y9, Y5
	VBROADCASTSS 12(SI), Y10
	VFMADD231PS  Y10, Y8, Y6
	VFMADD231PS  Y10, Y9, Y7
	ADDQ         $16, SI
	DECQ         CX
	JNZ          loopC

	TESTQ  R10, R10
	JZ     store
	VMAXPS Y11, Y0, Y0
	VMAXPS Y11, Y1, Y1
	VMAXPS Y11, Y2, Y2
	VMAXPS Y11, Y3, Y3
	VMAXPS Y11, Y4, Y4
	VMAXPS Y11, Y5, Y5
	VMAXPS Y11, Y6, Y6
	VMAXPS Y11, Y7, Y7

store:
	VMOVUPS Y0, (DX)
	VMOVUPS Y1, 32(DX)
	ADDQ    R8, DX
	VMOVUPS Y2, (DX)
	VMOVUPS Y3, 32(DX)
	ADDQ    R8, DX
	VMOVUPS Y4, (DX)
	VMOVUPS Y5, 32(DX)
	ADDQ    R8, DX
	VMOVUPS Y6, (DX)
	VMOVUPS Y7, 32(DX)
	VZEROUPPER
	RET

// func dot4x2(w0, w1, w2, w3, h0, h1 *float32, r int, b *[4]float32, z0, z1 *float32)
TEXT ·dot4x2(SB), NOSPLIT, $0-80
	MOVQ w0+0(FP), SI
	MOVQ w1+8(FP), DI
	MOVQ w2+16(FP), R8
	MOVQ w3+24(FP), R9
	MOVQ h0+32(FP), R10
	MOVQ h1+40(FP), R11
	MOVQ r+48(FP), CX
	MOVQ b+56(FP), DX
	MOVQ z0+64(FP), R12
	MOVQ z1+72(FP), R13
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y2, Y2, Y2
	VXORPS Y3, Y3, Y3
	VXORPS Y4, Y4, Y4
	VXORPS Y5, Y5, Y5
	VXORPS Y6, Y6, Y6
	VXORPS Y7, Y7, Y7

loopK:
	VMOVUPS     (SI), Y8
	VMOVUPS     (DI), Y9
	VMOVUPS     (R8), Y10
	VMOVUPS     (R9), Y11
	VMOVUPS     (R10), Y12
	VMOVUPS     (R11), Y13
	VFMADD231PS Y12, Y8, Y0
	VFMADD231PS Y13, Y8, Y1
	VFMADD231PS Y12, Y9, Y2
	VFMADD231PS Y13, Y9, Y3
	VFMADD231PS Y12, Y10, Y4
	VFMADD231PS Y13, Y10, Y5
	VFMADD231PS Y12, Y11, Y6
	VFMADD231PS Y13, Y11, Y7
	ADDQ        $32, SI
	ADDQ        $32, DI
	ADDQ        $32, R8
	ADDQ        $32, R9
	ADDQ        $32, R10
	ADDQ        $32, R11
	SUBQ        $8, CX
	JNZ         loopK

	// Y(w*2+s) holds class w's lane sums for step s. Two rounds of horizontal
	// adds and the high half added to the low give step s one vector of its
	// four classes' logits, which sit next to each other in z.
	VMOVUPS      (DX), X15
	VHADDPS      Y2, Y0, Y8
	VHADDPS      Y6, Y4, Y9
	VHADDPS      Y9, Y8, Y10
	VEXTRACTF128 $1, Y10, X11
	VADDPS       X11, X10, X10
	VADDPS       X10, X15, X10
	VMOVUPS      X10, (R12)
	VHADDPS      Y3, Y1, Y8
	VHADDPS      Y7, Y5, Y9
	VHADDPS      Y9, Y8, Y10
	VEXTRACTF128 $1, Y10, X11
	VADDPS       X11, X10, X10
	VADDPS       X10, X15, X10
	VMOVUPS      X10, (R13)
	VZEROUPPER
	RET

// func axpy(dst, src *float32, n int, k float32)
TEXT ·axpy(SB), NOSPLIT, $0-28
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         n+16(FP), CX
	VBROADCASTSS k+24(FP), Y0

loopA:
	CMPQ        CX, $32
	JLT         loopA8
	VMOVUPS     (SI), Y1
	VMOVUPS     32(SI), Y2
	VMOVUPS     64(SI), Y3
	VMOVUPS     96(SI), Y4
	VMOVUPS     (DI), Y5
	VMOVUPS     32(DI), Y6
	VMOVUPS     64(DI), Y7
	VMOVUPS     96(DI), Y8
	VFMADD231PS Y0, Y1, Y5
	VFMADD231PS Y0, Y2, Y6
	VFMADD231PS Y0, Y3, Y7
	VFMADD231PS Y0, Y4, Y8
	VMOVUPS     Y5, (DI)
	VMOVUPS     Y6, 32(DI)
	VMOVUPS     Y7, 64(DI)
	VMOVUPS     Y8, 96(DI)
	ADDQ        $128, DI
	ADDQ        $128, SI
	SUBQ        $32, CX
	JMP         loopA

loopA8:
	TESTQ       CX, CX
	JZ          doneA
	VMOVUPS     (SI), Y1
	VMOVUPS     (DI), Y5
	VFMADD231PS Y0, Y1, Y5
	VMOVUPS     Y5, (DI)
	ADDQ        $32, DI
	ADDQ        $32, SI
	SUBQ        $8, CX
	JMP         loopA8

doneA:
	VZEROUPPER
	RET

// func relu32(p *float32, n int)
TEXT ·relu32(SB), NOSPLIT, $0-16
	MOVQ   p+0(FP), DI
	MOVQ   n+8(FP), CX
	VXORPS Y0, Y0, Y0

loopR:
	VMOVUPS (DI), Y1
	VMOVUPS 32(DI), Y2
	VMOVUPS 64(DI), Y3
	VMOVUPS 96(DI), Y4
	VMAXPS  Y0, Y1, Y1
	VMAXPS  Y0, Y2, Y2
	VMAXPS  Y0, Y3, Y3
	VMAXPS  Y0, Y4, Y4
	VMOVUPS Y1, (DI)
	VMOVUPS Y2, 32(DI)
	VMOVUPS Y3, 64(DI)
	VMOVUPS Y4, 96(DI)
	ADDQ    $128, DI
	SUBQ    $32, CX
	JNZ     loopR
	VZEROUPPER
	RET

// func taps16(out, in, k *float32, off *int, taps, n int, b float32, relu int)
TEXT ·taps16(SB), NOSPLIT, $0-64
	MOVQ         out+0(FP), DI
	MOVQ         in+8(FP), SI
	MOVQ         k+16(FP), DX
	MOVQ         off+24(FP), BX
	MOVQ         taps+32(FP), R8
	MOVQ         n+40(FP), CX
	VBROADCASTSS b+48(FP), Y4
	MOVQ         relu+56(FP), R9
	VXORPS       Y5, Y5, Y5

	// Two blocks at a time while a row has them.
wideT:
	CMPQ    CX, $32
	JLT     restT
	VMOVUPS Y4, Y0
	VMOVUPS Y4, Y1
	VMOVUPS Y4, Y6
	VMOVUPS Y4, Y7
	XORQ    R10, R10 // tap

wideTap:
	MOVQ         (BX)(R10*8), R11
	VBROADCASTSS (DX)(R10*4), Y2
	VFMADD231PS  (SI)(R11*4), Y2, Y0
	VFMADD231PS  32(SI)(R11*4), Y2, Y1
	VFMADD231PS  64(SI)(R11*4), Y2, Y6
	VFMADD231PS  96(SI)(R11*4), Y2, Y7
	INCQ         R10
	CMPQ         R10, R8
	JLT          wideTap

	TESTQ  R9, R9
	JZ     storeWide
	VMAXPS Y5, Y0, Y0
	VMAXPS Y5, Y1, Y1
	VMAXPS Y5, Y6, Y6
	VMAXPS Y5, Y7, Y7

storeWide:
	VMOVUPS Y0, (DI)
	VMOVUPS Y1, 32(DI)
	VMOVUPS Y6, 64(DI)
	VMOVUPS Y7, 96(DI)
	ADDQ    $128, DI
	ADDQ    $128, SI
	SUBQ    $32, CX
	JMP     wideT

restT:
	TESTQ CX, CX
	JZ    doneT

	VMOVUPS Y4, Y0
	VMOVUPS Y4, Y1
	XORQ    R10, R10 // tap

tap:
	MOVQ         (BX)(R10*8), R11
	VBROADCASTSS (DX)(R10*4), Y2
	VFMADD231PS  (SI)(R11*4), Y2, Y0
	VFMADD231PS  32(SI)(R11*4), Y2, Y1
	INCQ         R10
	CMPQ         R10, R8
	JLT          tap

	TESTQ  R9, R9
	JZ     storeT
	VMAXPS Y5, Y0, Y0
	VMAXPS Y5, Y1, Y1

storeT:
	VMOVUPS Y0, (DI)
	VMOVUPS Y1, 32(DI)
	ADDQ    $64, DI
	ADDQ    $64, SI

doneT:
	VZEROUPPER
	RET

// func cpuid(leaf, sub uint32) (a, b, c, d uint32)
TEXT ·cpuid(SB), NOSPLIT, $0-24
	MOVL leaf+0(FP), AX
	MOVL sub+4(FP), CX
	CPUID
	MOVL AX, a+8(FP)
	MOVL BX, b+12(FP)
	MOVL CX, c+16(FP)
	MOVL DX, d+20(FP)
	RET

// func xgetbv() (lo, hi uint32)
TEXT ·xgetbv(SB), NOSPLIT, $0-8
	MOVL $0, CX
	XGETBV
	MOVL AX, lo+0(FP)
	MOVL DX, hi+4(FP)
	RET
