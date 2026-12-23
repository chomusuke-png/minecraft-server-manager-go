package procstats

import (
	"syscall"
	"time"
	"unsafe"
)

const processQueryLimitedInformation = 0x1000

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	getProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
	globalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	getSystemTimes       = kernel32.NewProc("GetSystemTimes")
	getDiskFreeSpaceEx   = kernel32.NewProc("GetDiskFreeSpaceExW")
)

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

// memoryStatusEx es MEMORYSTATUSEX de la API de Windows
type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availPhys            uint64
	totalPageFile        uint64
	availPageFile        uint64
	totalVirtual         uint64
	availVirtual         uint64
	availExtendedVirtual uint64
}

func machineMemory() (available, total uint64, err error) {
	status := memoryStatusEx{}
	status.length = uint32(unsafe.Sizeof(status))
	ok, _, callErr := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 {
		return 0, 0, callErr
	}
	return status.availPhys, status.totalPhys, nil
}

func machineCPU() (MachineSample, error) {
	var idle, kernel, user syscall.Filetime
	ok, _, callErr := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return MachineSample{}, callErr
	}
	// el tiempo del kernel incluye el que estuvo sin hacer nada
	total := filetimeDuration(kernel) + filetimeDuration(user)
	return MachineSample{Busy: total - filetimeDuration(idle), Total: total}, nil
}

func diskSpace(path string) (free, total uint64, err error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	ok, _, callErr := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), 0)
	if ok == 0 {
		return 0, 0, callErr
	}
	return free, total, nil
}
