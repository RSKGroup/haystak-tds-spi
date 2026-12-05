// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// The float functions answer the double nearest the true value, the last bit SQL Server's library answers for the logarithms, POWER, ATN2 and nearly always for the others; each result is written as CONVERT style 3 writes it and is SQL Server 2022's for the same arguments.
func TestTheFloatFunctionsAnswerTheLastBitSQLServerAnswers(t *testing.T) {
	b := declaredNumberBackend(t)
	cases := []struct{ sql, ids, err string }{
		{"SELECT CONVERT(varchar(40), EXP(CAST(7.1057 AS float)), 3)", "1.2188950126836460e+003", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(-19.4954 AS float)), 3)", "3.4139358603307015e-009", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(8.6891 AS float)), 3)", "5.9378357849585582e+003", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(-12.1958 AS float)), 3)", "5.0516279514611090e-006", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(-18.5595 AS float)), 3)", "8.7038533112689918e-009", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(17.1072 AS float)), 3)", "2.6888251447343916e+007", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(-11.1779 AS float)), 3)", "1.3979759841860202e-005", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(17.3591 AS float)), 3)", "3.4590858502860807e+007", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(390.6851 AS float)), 3)", "5.9679018646560458e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(555.3521 AS float)), 3)", "6.3196023270050974e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(384.5015 AS float)), 3)", "5.9519476901084403e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(321.9944 AS float)), 3)", "5.7745341540888298e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(787.0781 AS float)), 3)", "6.6683274811048587e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(849.5665 AS float)), 3)", "6.7447262193901283e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(499.5503 AS float)), 3)", "6.2137082937193338e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(444.0315 AS float)), 3)", "6.0958955058616260e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(702.7401 AS float)), 3)", "2.8467947361070758e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(805.7337 AS float)), 3)", "2.9061915284919628e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(261.1983 AS float)), 3)", "2.4169703460217891e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(546.4039 AS float)), 3)", "2.7375137904949161e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(969.4144 AS float)), 3)", "2.9865094665875769e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(637.5172 AS float)), 3)", "2.8044919063833582e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(543.9321 AS float)), 3)", "2.7355446893382513e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(249.6908 AS float)), 3)", "2.3974025408181436e+000", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(7.602 AS float), CAST(-2.592 AS float)), 3)", "5.2075682828506093e-003", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(4.049 AS float), CAST(-3.838 AS float)), 3)", "4.6665855590108203e-003", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(16.877 AS float), CAST(2.84 AS float)), 3)", "3.0585706104462884e+003", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(18.18 AS float), CAST(-4.505 AS float)), 3)", "2.1160677853523597e-006", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(13.914 AS float), CAST(-1.756 AS float)), 3)", "9.8197015779084903e-003", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(12.96 AS float), CAST(0.489 AS float)), 3)", "3.4999661634464183e+000", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(6.381 AS float), CAST(4.716 AS float)), 3)", "6.2496445815619072e+003", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(0.119 AS float), CAST(2.462 AS float)), 3)", "5.2965932039358773e-003", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(-3.705 AS float), CAST(-6.959 AS float)), 3)", "-2.6523590727795536e+000", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(5.142 AS float), CAST(-0.596 AS float)), 3)", "1.6861896135948113e+000", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(1.175 AS float), CAST(3.412 AS float)), 3)", "3.3165295615585749e-001", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(5.053 AS float), CAST(-4.492 AS float)), 3)", "2.2974877996790566e+000", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(-2.745 AS float), CAST(8.35 AS float)), 3)", "-3.1761314321467837e-001", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(0.587 AS float), CAST(-4.232 AS float)), 3)", "3.0037669412248902e+000", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(2.604 AS float), CAST(-4.805 AS float)), 3)", "2.6449620863890666e+000", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(5.427 AS float), CAST(-9.173 AS float)), 3)", "2.6073520725267221e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(119.363 AS float), CAST(17.01 AS float)), 3)", "1.6875456619417466e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(185.293 AS float), CAST(18.71 AS float)), 3)", "1.7828046101841326e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(313.047 AS float), CAST(3.37 AS float)), 3)", "4.7298485966731887e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(7.077 AS float), CAST(25.37 AS float)), 3)", "6.0516756355946044e-001", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(130.047 AS float), CAST(8.18 AS float)), 3)", "2.3161793329980256e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(497.825 AS float), CAST(14.9 AS float)), 3)", "2.2989330637718153e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(418.312 AS float), CAST(15.08 AS float)), 3)", "2.2246243540696535e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(319.715 AS float), CAST(5.79 AS float)), 3)", "3.2841660059371707e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(317.613 AS float), CAST(26.24 AS float)), 3)", "1.7631867816447397e+000", ""},
		{"SELECT CONVERT(varchar(40), LOG(CAST(261.829 AS float), CAST(22.63 AS float)), 3)", "1.7849304769719885e+000", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(7 AS int), CAST(0.5 AS float)), 3)", "2", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(3 AS int), CAST(2.5 AS float)), 3)", "15", ""},
		{"SELECT CONVERT(varchar(40), POWER(CAST(1.7 AS money), CAST(2.3 AS float)), 3)", "3.39", ""},
		{"SELECT CONVERT(varchar(40), COT(CAST(1.75 AS float)), 3)", "-1.8114695257159807e-001", ""},
		{"SELECT CONVERT(varchar(40), COT(CAST(0.3 AS float)), 3)", "3.2327281437658275e+000", ""},
		{"SELECT CONVERT(varchar(40), SIN(CAST(3.141592653589793 AS float)), 3)", "1.2246467991473532e-016", ""},
		{"SELECT CONVERT(varchar(40), ATN2(CAST(-3.705 AS float), CAST(-6.959 AS float)), 3)", "-2.6523590727795536e+000", ""},
		{"SELECT CONVERT(varchar(40), EXP(CAST(-20 AS float)), 3)", "2.0611536224385579e-009", ""},
		{"SELECT CONVERT(varchar(40), LOG10(CAST(1000 AS float)), 3)", "3.0000000000000000e+000", ""},
	}
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s: got %q %q, want %q %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}
