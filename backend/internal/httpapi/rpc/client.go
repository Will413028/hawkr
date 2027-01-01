package rpc

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
)

const ClientHeader = "X-Hawkr-Client"

const (
	clientNone    = "none"
	clientInvalid = "invalid"
)

var clientNames = []string{"web", "web-server", "admin", "ios"}

var clientVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,64}$`)

type Client struct {
	Name    string
	Version string
}

func ParseClient(header http.Header) Client {
	values := header.Values(ClientHeader)
	if len(values) == 0 {
		return Client{}
	}
	name, version, _ := strings.Cut(values[0], "/")
	if len(values) > 1 || !slices.Contains(clientNames, name) || !clientVersion.MatchString(version) {
		return Client{Name: clientInvalid}
	}
	return Client{Name: name, Version: version}
}

func clientLabel(header http.Header) string {
	if name := ParseClient(header).Name; name != "" {
		return name
	}
	return clientNone
}

func clientLabels() []string {
	return append(slices.Clone(clientNames), clientInvalid, clientNone)
}
