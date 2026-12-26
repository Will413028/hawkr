package arch

const assemblyDir = "internal/assembly"

var moduleConstructorNames = []string{"New", "NewWorker", "NewRetention", "NewSubscriber"}

var moduleConstructorDirs = []string{assemblyDir, "internal/testkit"}

var moduleConstructorFiles = map[string]string{
	"internal/app/admin_role.go": "identity",
	"internal/app/identity.go":   "identity",
	"internal/app/payment.go":    "payment",
}

func ModuleConstructorProblems(filename string, src []byte, modules []string) ([]string, error) {
	var problems []string
	for _, m := range modules {
		if moduleConstructorFiles[filename] == m {
			continue
		}
		res, err := CheckRestrictedPackageCalls(filename, src, RestrictedPackageCalls{
			ImportPath:  modulesPath + m,
			Names:       moduleConstructorNames,
			AllowedDirs: moduleConstructorDirs,
			Why:         "模組只在 internal/assembly 組裝",
		})
		if err != nil {
			return nil, err
		}
		problems = append(problems, res.Violations...)
	}
	return problems, nil
}
