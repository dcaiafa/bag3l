package vm

type Closure struct {
	fn   *Fn
	caps []ValueRef
}

func (c *Closure) String() string { return "<func>" }
func (c *Closure) Type() *Type    { return FuncType }

func (c *Closure) Call(m *VM, args []Value, nRet int) ([]Value, error) {
	// Closure calls are handled directly by the VM.
	panic("not called")
}
