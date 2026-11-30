package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// perfAttr mirrors struct perf_event_attr (PERF_ATTR_SIZE_VER8, 136 bytes).
type perfAttr struct {
	Type             uint32
	Size             uint32
	Config           uint64
	SamplePeriod     uint64
	SampleType       uint64
	ReadFormat       uint64
	Flags            uint64
	WakeupEvents     uint32
	BpType           uint32
	Config1          uint64
	Config2          uint64
	BranchSampleType uint64
	SampleRegsUser   uint64
	SampleStackUser  uint32
	Clockid          int32
	SampleRegsIntr   uint64
	AuxWatermark     uint32
	SampleMaxStack   uint16
	Reserved2        uint16
	AuxSampleSize    uint32
	Reserved3        uint32
	SigData          uint64
	Config3          uint64
}

const (
	perfTypeHardware = 0

	perfFlagInherit       = 1 << 1
	perfFlagExcludeKernel = 1 << 5
	perfFlagExcludeHV     = 1 << 6

	perfFormatTotalTimeEnabled = 1 << 0
	perfFormatTotalTimeRunning = 1 << 1

	perfFlagFdCloexec = 1 << 3
)

// hwCounters are the hardware events collected for every run, in the order
// they appear in counterSet.
var hwCounters = []struct {
	Name   string
	Config uint64
}{
	{"cycles", 0},
	{"instructions", 1},
	{"branches", 4},
	{"branch-misses", 5},
}

// counterSet is a set of user-mode hardware counters attached to the calling
// OS thread, with inherit, so that they also count the children the thread
// forks (and the threads those create). The caller must have locked the
// goroutine to its thread.
type counterSet struct {
	fds []int
}

// counterValue is one reading: the count and how long the counter was enabled
// and actually on the PMU (they differ when the kernel multiplexes counters).
type counterValue struct {
	Value, Enabled, Running uint64
}

func openCounters() (*counterSet, error) {
	cs := &counterSet{}
	for _, hw := range hwCounters {
		attr := perfAttr{
			Type:       perfTypeHardware,
			Size:       uint32(unsafe.Sizeof(perfAttr{})),
			Config:     hw.Config,
			ReadFormat: perfFormatTotalTimeEnabled | perfFormatTotalTimeRunning,
			Flags:      perfFlagInherit | perfFlagExcludeKernel | perfFlagExcludeHV,
		}
		fd, _, errno := syscall.Syscall6(
			syscall.SYS_PERF_EVENT_OPEN,
			uintptr(unsafe.Pointer(&attr)),
			0,           // pid: the calling thread
			^uintptr(0), // cpu: any
			^uintptr(0), // group_fd: none
			perfFlagFdCloexec,
			0)
		if errno != 0 {
			return nil, fmt.Errorf("perf_event_open(%s): %w", hw.Name, errno)
		}
		cs.fds = append(cs.fds, int(fd))
	}
	return cs, nil
}

func (cs *counterSet) Read() ([]counterValue, error) {
	vals := make([]counterValue, len(cs.fds))
	var buf [24]byte
	for i, fd := range cs.fds {
		n, err := syscall.Read(fd, buf[:])
		if err != nil {
			return nil, err
		}
		if n != len(buf) {
			return nil, fmt.Errorf("short read from counter %d: %d bytes", i, n)
		}
		vals[i] = *(*counterValue)(unsafe.Pointer(&buf[0]))
	}
	return vals, nil
}

// pinThread restricts the calling OS thread, and therefore the children it
// forks, to one CPU. It is what taskset -c <cpu> does before it execs.
func pinThread(cpu int) error {
	var mask [16]uint64 // 1024 CPUs
	mask[cpu/64] |= 1 << (uint(cpu) % 64)
	_, _, errno := syscall.RawSyscall(
		syscall.SYS_SCHED_SETAFFINITY,
		0,
		uintptr(len(mask)*8),
		uintptr(unsafe.Pointer(&mask[0])))
	if errno != 0 {
		return fmt.Errorf("sched_setaffinity(%d): %w", cpu, errno)
	}
	return nil
}

// readRunTimes returns, for each CPU, the nanoseconds tasks have run on it
// (the rq_cpu_time field of /proc/schedstat; idle time is not included). The
// difference of two readings is the busy time of the CPU in between, with
// nanosecond resolution.
func readRunTimes() (map[int]int64, error) {
	data, err := os.ReadFile("/proc/schedstat")
	if err != nil {
		return nil, err
	}
	times := make(map[int]int64)
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		cpu, err := strconv.Atoi(f[0][3:])
		if err != nil {
			continue
		}
		ns, err := strconv.ParseInt(f[7], 10, 64)
		if err != nil {
			return nil, err
		}
		times[cpu] = ns
	}
	return times, nil
}

// siblingOf returns the other hardware thread of the core cpu belongs to, or
// -1 if the core has no other thread.
func siblingOf(cpu int) int {
	path := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/thread_siblings_list", cpu)
	data, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	for _, part := range strings.Split(strings.TrimSpace(string(data)), ",") {
		n, err := strconv.Atoi(part)
		if err == nil && n != cpu {
			return n
		}
	}
	return -1
}
