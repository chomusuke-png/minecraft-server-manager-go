package procstats

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// en Linux el kernel cuenta la CPU en ticks de 1/100 de segundo (USER_HZ), que
// es fijo para lo que se ve desde /proc
const ticksPerSecond = 100

func read(pid int) (Sample, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return Sample{}, err
	}
	// el nombre del proceso va entre parentesis y puede tener espacios: los
	// campos se cuentan despues del ultimo ')'
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) < 13 {
		return Sample{}, ErrUnsupported
	}
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)

	statm, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/statm")
	if err != nil {
		return Sample{}, err
	}
	pages := strings.Fields(string(statm))
	var resident uint64
	if len(pages) > 1 {
		resident, _ = strconv.ParseUint(pages[1], 10, 64)
	}

	return Sample{
		CPU:    time.Duration(utime+stime) * time.Second / ticksPerSecond,
		Memory: resident * uint64(os.Getpagesize()),
	}, nil
}

func machineMemory() (available, total uint64, err error) {
	info, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	// "MemTotal:       16314280 kB"
	values := map[string]uint64{}
	for line := range strings.Lines(string(info)) {
		if fields := strings.Fields(line); len(fields) >= 2 {
			kilobytes, _ := strconv.ParseUint(fields[1], 10, 64)
			values[fields[0]] = kilobytes * 1024
		}
	}
	available, known := values["MemAvailable:"]
	total = values["MemTotal:"]
	if !known || total == 0 {
		return 0, 0, ErrUnsupported
	}
	return available, total, nil
}

func machineCPU() (MachineSample, error) {
	stat, err := os.ReadFile("/proc/stat")
	if err != nil {
		return MachineSample{}, err
	}
	// "cpu  user nice system idle iowait irq softirq steal guest guest_nice".
	// los dos ultimos ya vienen contados en user y nice
	line, _, _ := strings.Cut(string(stat), "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return MachineSample{}, ErrUnsupported
	}
	var sample MachineSample
	for i, field := range fields[1:9] {
		ticks, _ := strconv.ParseUint(field, 10, 64)
		spent := time.Duration(ticks) * time.Second / ticksPerSecond
		sample.Total += spent
		// idle y iowait son tiempo sin trabajar
		if i != 3 && i != 4 {
			sample.Busy += spent
		}
	}
	return sample, nil
}

func diskSpace(path string) (free, total uint64, err error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, err
	}
	block := uint64(stat.Bsize)
	// Bavail no cuenta lo reservado para root
	return stat.Bavail * block, stat.Blocks * block, nil
}
