/*
Copyright 2025 The llm-d Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package proxy

import (
	"net/http"

	"github.com/llm-d/llm-d-inference-scheduler/pkg/common"
)

// audioSpeechHandler handles /v1/audio/speech requests.
// For TTS workloads, disaggregation is generally not beneficial since compute
// is dominated by the decode phase. Requests are proxied directly to the
// target pod unless a prefill header is present (e.g. for omni models with
// Thinker/Talker disaggregation).
func (s *Server) audioSpeechHandler(w http.ResponseWriter, r *http.Request) {
	prefillPodHostPort := r.Header.Get(common.PrefillPodHeader)

	if prefillPodHostPort == "" {
		s.logger.V(4).Info("audio/speech: monolithic execution (no disaggregation)")
		s.decoderProxy.ServeHTTP(w, r)
		return
	}

	if !s.allowlistValidator.IsAllowed(prefillPodHostPort) {
		s.logger.Error(nil, "SSRF protection: prefill target not in allowlist",
			"target", prefillPodHostPort,
			"clientIP", r.RemoteAddr,
			"requestPath", r.URL.Path)
		http.Error(w, "Forbidden: prefill target not allowed by SSRF protection", http.StatusForbidden)
		return
	}

	s.logger.V(4).Info("audio/speech: disaggregated execution (omni model Thinker/Talker)",
		"prefillTarget", prefillPodHostPort)
	s.runConnectorProtocol(w, r, prefillPodHostPort)
}
