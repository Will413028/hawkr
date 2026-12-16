package handler

import "github.com/gin-gonic/gin"

func getAccountType(c *gin.Context) int {
	accountType, _ := c.Get("accountType")
	code, _ := accountType.(int)
	return code
}
