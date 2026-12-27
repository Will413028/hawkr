package policy

import "slices"

type AppealPath string

const AppealNone AppealPath = "NONE"

func AppealPaths() []AppealPath { return []AppealPath{AppealNone} }

func (p AppealPath) Valid() bool { return slices.Contains(AppealPaths(), p) }

type RestoreCause string

const RestoreAppealAccepted RestoreCause = "APPEAL_ACCEPTED"
