package arch

import "slices"

const assemblyDir = "internal/assembly"

var moduleConstructorNames = []string{"New", "NewWorker", "NewRetention", "NewSubscriber"}

var moduleConstructorDirs = []string{assemblyDir, "internal/testkit"}

var moduleConstructorFiles = []string{"internal/app/admin_role.go", "internal/app/identity.go", "internal/app/payment.go"}

func ModuleConstructorProblems(filename string, src []byte, modules []string) ([]string, error) {
	if slices.Contains(moduleConstructorFiles, filename) {
		return nil, nil
	}
	var problems []string
	for _, m := range modules {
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
