package reactive

// Scope is where the code running belongs besides its owner: for ui, the
// window whose context is current. A memo, effect, binding or watch keeps
// the scope it was made in and runs again in it, whatever code's write or
// read makes it run: a handler of another window, or code of none.
type Scope struct {
	// Enter makes the scope the one the code runs in, calling SetScope,
	// until the function it returns runs.
	Enter func() (leave func())
}

// scope is the scope the code running is in, nil for none.
var scope *Scope

// SetScope tells the scope the code runs in from now, nil for none.
func SetScope(s *Scope) { scope = s }

// rerun computes n, made before, in the scope it was made in.
func rerun(n *node) bool {
	if n.scope == nil || n.scope == scope {
		return n.self.compute()
	}
	defer n.scope.Enter()()
	return n.self.compute()
}
