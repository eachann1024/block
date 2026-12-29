#include "textflag.h"

// Each group reads 16 BGRA pixels before writing 16 RGB differences.
// Carry the last source pixel across groups, starting with black on each row.
TEXT ·filterBGRA16NEON(SB), NOSPLIT, $0-16
 MOVD row+0(FP), R0
 MOVD groups+8(FP), R1
 MOVD R0, R2
 VEOR V4.B16, V4.B16, V4.B16
 VEOR V5.B16, V5.B16, V5.B16
 VEOR V6.B16, V6.B16, V6.B16
loop:
 VLD4.P 64(R0), [V0.B16, V1.B16, V2.B16, V3.B16]
 VEXT $15, V0.B16, V4.B16, V16.B16
 VEXT $15, V1.B16, V5.B16, V17.B16
 VEXT $15, V2.B16, V6.B16, V18.B16
 VSUB V18.B16, V2.B16, V20.B16
 VSUB V17.B16, V1.B16, V21.B16
 VSUB V16.B16, V0.B16, V22.B16
 VMOV V0.B16, V4.B16
 VMOV V1.B16, V5.B16
 VMOV V2.B16, V6.B16
 VST3.P [V20.B16, V21.B16, V22.B16], 48(R2)
 SUBS $1, R1
 BNE loop
 RET
