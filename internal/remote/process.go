package remote

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var exe string

func find() int {
	h, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for e = windows.Process32First(h, &entry); e == nil; e = windows.Process32Next(h, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "cc-switch.exe") {
			continue
		}
		proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		size := uint32(len(buf))
		err = windows.QueryFullProcessImageName(proc, 0, &buf[0], &size)
		windows.CloseHandle(proc)
		if err == nil && strings.EqualFold(windows.UTF16ToString(buf), exe) {
			return int(entry.ProcessID)
		}
	}
	return 0
}
