package vm

// SetErrLogger replaces the function that the VM logs the error of a coroutine
// with when the coroutine ends with one, and that, by default, prints it on the
// standard error. It is how the debugger puts what the program reports through the
// same writers as the rest of its output (specs/debugger.md, 13.1, forwardOutput).
// logger must not be nil. It must be called before Run.
func (m *VM) SetErrLogger(logger func(err error)) {
	m.errLogger = logger
}
