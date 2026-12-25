package spaces4cockpit

var ContactBriefDisplayName = contactBriefDisplayName

// SetCreateSpace replaces the Sneat space creation flow.
func (a *Adapter) SetCreateSpace(fn CreateSpaceFunc) { a.createSpace = fn }
