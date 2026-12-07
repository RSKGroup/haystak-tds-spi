// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package culture

import (
	"sort"
	"strconv"
	"sync"
	"time"
)

// umAlQuraMonths has three hex digits for each Hijri year 1318 to 1500, bit m-1 set where month m has 30 days and clear for 29, read day by day from SQL Server 2022 over 30 April 1900 to 16 November 2077; the calendar is a table, no formula gives it.
const umAlQuraMonths = "" +
	"2ea6e9ed2ea4d4aa96536ab5daaba4b49a9352ba574b6ab55aad55d2aa564ae95d2ec6d56aa5554ab95b2ba575bb2" +
	"7647496552ab55bada6d4ec9d92d25a4d2ad56db6ab52aa5a4b4979372b6575d6ad52a9692d25d4ddada5d4da9d52" +
	"aaa4d69b63747697526a554baab55aad5dd2da4d49a9552da5d55aad56aa69552ba574ae97656cb55aaaa554ad95d" +
	"2da5d9db2ba4b4aa552b5575b6abd2bc4b89a9552d5adb6a6d4dc9d92aa69562ae56d36ab55aaa94d49d95d2ba5b5" +
	"5aad55a9a92e26e55dada6d46a554ba9754eaae5acba9d92b2564bcab55ab556d2ea5e4aa9552daad36c7596d2695" +
	"52da5b4ba9ba3b4b69b52aa64b696d2ec6d9eb2d54d2aa564ae96dd6ab54b29a9352ba57536ab56aae93"

const (
	umAlQuraFirst = 1318
	umAlQuraYears = 183
	umAlQuraEpoch = -25448
)

func umAlQuraMonthLength(y, m int) int {
	v, err := strconv.ParseUint(umAlQuraMonths[(y-umAlQuraFirst)*3:(y-umAlQuraFirst)*3+3], 16, 16)
	if err != nil || v>>(m-1)&1 == 0 {
		return 29
	}
	return 30
}

var umAlQuraStarts = sync.OnceValue(func() []int {
	starts := make([]int, umAlQuraYears+1)
	for i := 0; i < umAlQuraYears; i++ {
		starts[i+1] = starts[i]
		for m := 1; m <= 12; m++ {
			starts[i+1] += umAlQuraMonthLength(umAlQuraFirst+i, m)
		}
	}
	return starts
})

func umAlQuraFields(days int) (y, m, d int, ok bool) {
	starts := umAlQuraStarts()
	if days < 0 || days >= starts[umAlQuraYears] {
		return 0, 0, 0, false
	}
	i := sort.Search(umAlQuraYears, func(i int) bool { return starts[i+1] > days })
	y, days = umAlQuraFirst+i, days-starts[i]
	for m = 1; days >= umAlQuraMonthLength(y, m); m++ {
		days -= umAlQuraMonthLength(y, m)
	}
	return y, m, days + 1, true
}

func umAlQuraDate(y, m, d int) (time.Time, bool) {
	if y < umAlQuraFirst || y >= umAlQuraFirst+umAlQuraYears || m < 1 || m > 12 || d < 1 || d > umAlQuraMonthLength(y, m) {
		return time.Time{}, false
	}
	n := umAlQuraStarts()[y-umAlQuraFirst] + d - 1
	for i := 1; i < m; i++ {
		n += umAlQuraMonthLength(y, i)
	}
	return time.Unix(int64(n+umAlQuraEpoch)*86400, 0).UTC(), true
}
