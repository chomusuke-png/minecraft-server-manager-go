package procstats

import (
	"syscall"
	"time"
	"unsafe"
)

const processQueryLimitedInformation = 0x1000

var getProcessMemoryInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters es PROCESS_MEMORY_COUNTERS de la API de Windows
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

func read(pid int) (Sample, error) {
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return Sample{}, err
	}
	defer syscall.CloseHandle(handle)

	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return Sample{}, err
	}

	counters := processMemoryCounters{}
	counters.cb = uint32(unsafe.Sizeof(counters))
	ok, _, callErr := getProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.cb))
	if ok == 0 {
		return Sample{}, callErr
	}

	return Sample{
		CPU:    filetimeDuration(kernel) + filetimeDuration(user),
		Memory: uint64(counters.workingSetSize),
	}, nil
}

// los tiempos de proceso vienen en unidades de 100 nanosegundos
func filetimeDuration(ft syscall.Filetime) time.Duration {
	return time.Duration(int64(ft.HighDateTime)<<32|int64(ft.LowDateTime)) * 100
}
