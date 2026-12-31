package httpapi

func isViewerDependent(procedure string) bool { return customerProcedures[procedure].viewerDependent }
