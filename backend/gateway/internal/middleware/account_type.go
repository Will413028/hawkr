package middleware

const (
	AccountTypeBuyer          = 1
	AccountTypeSeller         = 2
	AccountTypeSellerAndBuyer = 3
	AccountTypeAdmin          = 4
)

func IsBuyer(code int) bool {
	return code == AccountTypeBuyer || code == AccountTypeSellerAndBuyer
}

func IsSeller(code int) bool {
	return code == AccountTypeSeller || code == AccountTypeSellerAndBuyer
}

func IsAdmin(code int) bool {
	return code == AccountTypeAdmin
}
