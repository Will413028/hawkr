package media

import "github.com/Will413028/hawkr/backend/internal/modules/media/internal/upload"

type ProcessFunc = upload.ProcessFunc

func NewWithProcess(d Deps, process ProcessFunc) *Module { return newModule(d, process) }
