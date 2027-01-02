package ids

func CaseOfReturnRequest(id ReturnRequestID) AfterSaleCaseID {
	return From[AfterSaleCaseID](id.u)
}

func CaseOfNotReceivedReport(id NotReceivedReportID) AfterSaleCaseID {
	return From[AfterSaleCaseID](id.u)
}
