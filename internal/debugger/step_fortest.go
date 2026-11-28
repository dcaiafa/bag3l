package debugger

// SteppingForTest reports whether a step is in progress: one that StepInto,
// StepOver or StepOut started and that has not ended. It is for the tests, in other
// packages, which check that a step does not outlive what ends it.
func (e *Engine) SteppingForTest() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.step.Active()
}
