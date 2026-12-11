package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/takeshy/speech-popup/internal/config"
	"github.com/takeshy/speech-popup/internal/i18n"
)

var vertexSpeechURLPattern = regexp.MustCompile(`^https://([^/]+)/v1beta1/projects/[a-zA-Z0-9][a-zA-Z0-9_-]*/locations/(global|us|eu)/publishers/google/models/([^/]+):generateContent$`)

// Check the host, location and model together before retrieving credentials.
func validVertexSpeechURL(raw string) bool {
	match := vertexSpeechURLPattern.FindStringSubmatch(raw)
	if match == nil || match[1] != config.VertexHost(match[2]) {
		return false
	}
	if match[2] == "global" {
		return match[3] == "gemini-3.5-transcribe-preview"
	}
	return match[3] == "gemini-transcribe-1"
}

// VertexSpeechHTTPRequest posts a recording to Vertex AI, attaching the stored
// Google OAuth access token.
func (a *App) VertexSpeechHTTPRequest(request ExternalHTTPRequest) (*ExternalHTTPResponse, error) {
	return vertexSpeechHTTPRequest(request, a.vertexOAuthAccessToken, func(r ExternalHTTPRequest) (*ExternalHTTPResponse, error) {
		return a.doExternalHTTPRequest(r, false)
	})
}

func vertexSpeechHTTPRequest(request ExternalHTTPRequest, accessToken func() (string, error), send func(ExternalHTTPRequest) (*ExternalHTTPResponse, error)) (*ExternalHTTPResponse, error) {
	if !validVertexSpeechURL(request.URL) || request.Method != "POST" {
		return nil, fmt.Errorf("invalid Vertex AI speech endpoint or method")
	}
	token, err := accessToken()
	if err != nil {
		// OAuth errors can quote remote responses; do not surface those.
		return nil, fmt.Errorf("%s", i18n.T("Vertex AI の認証を取得できません。設定で Google に接続し直してください。"))
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("%s", i18n.T("Vertex AI を使うには Google へのログインが必要です。"))
	}
	request.Headers = map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + token}
	return send(request)
}
