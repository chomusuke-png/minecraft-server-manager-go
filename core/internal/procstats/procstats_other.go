//go:build !linux && !windows

package procstats

func read(pid int) (Sample, error) {
	return Sample{}, ErrUnsupported
}

func machineMemory() (available, total uint64, err error) {
	return 0, 0, ErrUnsupported
}

func machineCPU() (MachineSample, error) {
	return MachineSample{}, ErrUnsupported
}

func diskSpace(string) (free, total uint64, err error) {
	return 0, 0, ErrUnsupported
}
