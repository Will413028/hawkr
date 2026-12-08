package mediaurl

import (
	"fmt"
	"strings"
)

func BuildURL(baseURL, objectKey string) string {
	return BuildImageURL(baseURL, "original", objectKey)
}

func BuildImageURL(baseURL, preset, objectKey string) string {
	if objectKey == "" {
		return ""
	}
	if strings.HasPrefix(objectKey, "http") {
		return objectKey
	}
	if baseURL == "" {
		return objectKey
	}
	return strings.TrimRight(baseURL, "/") + "/i/" + preset + "/" + objectKey
}

func ValidateObjectKey(key string, allowedPrefixes ...string) error {
	if key == "" {
		return fmt.Errorf("objectKey 不可為空")
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return fmt.Errorf("objectKey 不可為完整 URL: %s", key)
	}
	if strings.Contains(key, "..") {
		return fmt.Errorf("objectKey 不可含 .. : %s", key)
	}
	if len(allowedPrefixes) > 0 {
		for _, p := range allowedPrefixes {
			if strings.HasPrefix(key, p) {
				return nil
			}
		}
		return fmt.Errorf("objectKey 前綴不在白名單: %s", key)
	}
	return nil
}

func NormalizeToObjectKey(value string, knownBases []string, allowedPrefixes []string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		for _, base := range knownBases {
			if base == "" {
				continue
			}
			prefix := strings.TrimRight(base, "/") + "/"
			if strings.HasPrefix(value, prefix) {
				key := stripImageGatewayPath(strings.TrimPrefix(value, prefix))
				if err := ValidateObjectKey(key, allowedPrefixes...); err != nil {
					return "", err
				}
				return key, nil
			}
		}
		return "", fmt.Errorf("圖片 URL 非本平台媒體域名，禁止回存: %s", value)
	}
	if err := ValidateObjectKey(value, allowedPrefixes...); err != nil {
		return "", err
	}
	return value, nil
}

func StripPrefix(baseURL, value string) string {
	if value == "" {
		return ""
	}
	prefix := strings.TrimRight(baseURL, "/") + "/"
	if !strings.HasPrefix(value, prefix) {
		return value
	}
	return stripImageGatewayPath(strings.TrimPrefix(value, prefix))
}

func stripImageGatewayPath(rest string) string {
	const gwPrefix = "i/"
	if !strings.HasPrefix(rest, gwPrefix) {
		return rest
	}
	afterI := rest[len(gwPrefix):]
	if idx := strings.IndexByte(afterI, '/'); idx >= 0 {
		return afterI[idx+1:]
	}
	return rest
}
