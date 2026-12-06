// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/infoschema"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
)

var systemViews struct {
	once    sync.Once
	sys, is map[string]bool
}

// isSystemView reports whether a name is a view of the sys or INFORMATION_SCHEMA schema the gateway answers.
func isSystemView(schema, name string) bool {
	systemViews.once.Do(func() {
		systemViews.sys, systemViews.is = map[string]bool{}, map[string]bool{}
		for _, n := range sysviews.SupportedViews() {
			systemViews.sys[strings.ToLower(n)] = true
		}
		for _, n := range infoschema.SupportedViews() {
			systemViews.is[strings.ToLower(n)] = true
		}
	})
	if strings.EqualFold(schema, "sys") {
		return systemViews.sys[strings.ToLower(name)]
	}
	return systemViews.is[strings.ToLower(name)]
}
