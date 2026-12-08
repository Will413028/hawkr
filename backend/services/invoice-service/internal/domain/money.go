package domain

func Untax(gross int64) int64 {
	if gross <= 0 {
		return 0
	}
	return (gross*20 + 10) / 21
}

func TaxOf(gross int64) int64 { return gross - Untax(gross) }
