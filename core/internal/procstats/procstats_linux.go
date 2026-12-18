package procstats

import (
	"os"
	"strconv"
	"strings"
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
