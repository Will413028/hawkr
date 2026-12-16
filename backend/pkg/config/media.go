package config

const MediaBaseURLEnvKey = "MEDIA_BASE_URL"

func MediaBaseURLMissing(mediaBaseURL string) bool {
	return mediaBaseURL == ""
}
