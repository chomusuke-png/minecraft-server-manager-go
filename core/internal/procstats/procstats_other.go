//go:build !linux && !windows

package procstats

func read(pid int) (Sample, error) {
	return Sample{}, ErrUnsupported
}
