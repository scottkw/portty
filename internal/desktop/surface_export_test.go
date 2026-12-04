package desktop

// Test-only seams of surface.go, in their own file so the surface tests do not
// share export_test.go with the other plans.

// RestartSourceForTest is the stall-recovery path: stop the source and start a
// new one for the viewers that remain.
func (m *Manager) RestartSourceForTest() error { return m.restartSource() }

// SourceMarkForTest is what ensureSource snapshots to identify the source it
// judges; RestartSourceIfMarkForTest is its restart, which does nothing when the
// current source is not the one the mark was taken from.
func (m *Manager) SourceMarkForTest() any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fanDone
}

func (m *Manager) RestartSourceIfMarkForTest(mark any) error {
	judged := mark.(chan struct{})
	return m.restartSourceIf(func() bool { return m.fanDone == judged })
}

// SetViewerRightsForTest changes a connected viewer's rights (a Phase 22 guest
// has fewer than the own-account viewer every loopback viewer gets).
func (m *Manager) SetViewerRightsForTest(id ViewerID, r Rights) {
	m.vmu.Lock()
	defer m.vmu.Unlock()
	if v := m.viewers[id]; v != nil {
		v.Rights = r
		v.setRightsBits(r)
	}
}
