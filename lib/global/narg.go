package global

import "github.com/dcaiafa/bag3l/internal/vm"

// narg0 runs on the native frame of narg, the one the generated wrapper runs
// on: GetCallerNArg reads the frame below it, which is the caller's.
func narg0(m *vm.VM) (int64, error) {
	return int64(m.GetCallerNArg()), nil
}
