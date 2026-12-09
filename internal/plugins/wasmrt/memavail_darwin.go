//go:build darwin

package wasmrt

import "golang.org/x/sys/unix"

func availableOSMemoryBytes() (uint64, bool) {
	pageSize, err := unix.SysctlUint32("vm.pagesize")
	if err != nil || pageSize == 0 {
		if ps, err2 := unix.SysctlUint32("hw.pagesize"); err2 == nil && ps > 0 {
			pageSize = ps
		} else {
			pageSize = 4096
		}
	}
	freePages, err := unix.SysctlUint32("vm.page_free_count")
	if err != nil {
		return 0, false
	}
	totalPages := uint64(freePages)
	if v, err := unix.SysctlUint32("vm.page_speculative_count"); err == nil {
		totalPages += uint64(v)
	}
	if v, err := unix.SysctlUint32("vm.page_purgeable_count"); err == nil {
		totalPages += uint64(v)
	}
	if v, err := unix.SysctlUint32("vm.page_pageable_external_count"); err == nil {
		totalPages += uint64(v)
	}
	return totalPages * uint64(pageSize), true
}
