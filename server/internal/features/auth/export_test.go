package auth

// SetupCodeForTest exposes the first-admin code to the external test package.
func (s *service) SetupCodeForTest() string { return s.setupCode() }
