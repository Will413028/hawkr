package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/config"
	"github.com/gin-gonic/gin"
)

const docsBaseDir = "docs"

const (
	docsCookieKey  = "docs_session"
	docsSessionTTL = 24 * time.Hour
)

type Docs struct {
	username string
	password string
	signKey  []byte
}

func NewDocs(cfg config.DocsConfig) *Docs {
	return &Docs{username: cfg.Username, password: cfg.Password, signKey: []byte(cfg.SignKey)}
}

func (d *Docs) Enabled() bool {
	return d != nil && d.username != "" && d.password != "" && len(d.signKey) > 0
}

func (d *Docs) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Param("filepath")
		if path == "/login" {
			c.Next()
			return
		}
		cookie, err := c.Cookie(docsCookieKey)
		if err != nil || !d.validateSession(cookie) {
			c.Redirect(http.StatusFound, "/docs/login")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (d *Docs) Login(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, docsLoginTemplate)
}

func (d *Docs) LoginPost(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")

	if d.credentialsMatch(username, password) {
		token := d.generateSession()
		c.SetCookie(docsCookieKey, token, int(docsSessionTTL.Seconds()), "/docs", "", false, true)
		c.Redirect(http.StatusFound, "/docs/")
		return
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, docsLoginErrorTemplate)
}

func (d *Docs) Logout(c *gin.Context) {
	c.SetCookie(docsCookieKey, "", -1, "/docs", "", false, true)
	c.Redirect(http.StatusFound, "/docs/login")
}

func (d *Docs) Viewer(c *gin.Context) {
	reqPath := c.Param("filepath")

	if reqPath == "/login" {
		d.Login(c)
		return
	}
	if reqPath == "/logout" {
		d.Logout(c)
		return
	}

	if reqPath == "" || reqPath == "/" {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, docsifyIndexHTML)
		return
	}

	cleanPath := filepath.Clean(strings.TrimPrefix(reqPath, "/"))
	fullPath := filepath.Join(docsBaseDir, cleanPath)

	if !strings.HasPrefix(filepath.Clean(fullPath), docsBaseDir) {
		c.String(http.StatusForbidden, "forbidden")
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		c.String(http.StatusNotFound, "not found")
		return
	}

	switch {
	case strings.HasSuffix(fullPath, ".md"):
		c.Header("Content-Type", "text/plain; charset=utf-8")
	case strings.HasSuffix(fullPath, ".json"):
		c.Header("Content-Type", "application/json; charset=utf-8")
	}

	c.File(fullPath)
}

func (d *Docs) credentialsMatch(username, password string) bool {
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(d.username)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(d.password)) == 1
	return userOK && passOK
}

func (d *Docs) generateSession() string {
	expiry := time.Now().Add(docsSessionTTL).Unix()
	payload := strconv.FormatInt(expiry, 10)
	mac := hmac.New(sha256.New, d.signKey)
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "|" + sig
}

func (d *Docs) validateSession(token string) bool {
	parts := strings.SplitN(token, "|", 2)
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	if time.Now().Unix() > expiry {
		return false
	}
	mac := hmac.New(sha256.New, d.signKey)
	mac.Write([]byte(parts[0]))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(parts[1]), []byte(expectedSig))
}
