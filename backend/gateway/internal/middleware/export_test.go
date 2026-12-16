package middleware

func SetDiagnosticBodyLoggingConfigPathForTest(t interface{ Cleanup(func()) }, path string) {
	orig := diagnosticBodyLoggingConfigPath
	diagnosticBodyLoggingConfigPath = path
	t.Cleanup(func() { diagnosticBodyLoggingConfigPath = orig })
}
