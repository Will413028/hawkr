package requestid

import "uuid"

func IsV4(id uuid.UUID) bool {
	return id[6]>>4 == 4 && id[8]>>6 == 0b10
}
