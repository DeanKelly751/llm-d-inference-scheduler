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

// imagesGenerationsHandler handles /v1/images/generations requests.
// Diffusion models use iterative denoising rather than autoregressive decoding.
// Disaggregation for diffusion operates on the encode/denoise axis: prompt
// encoding (CLIP/T5 embeddings) is fast and batchable while denoising is
// GPU-intensive. When a prefill header is present, the request follows the
// encode/denoise disaggregation path.
func (s *Server) imagesGenerationsHandler(w http.ResponseWriter, r *http.Request) {
	prefillPodHostPort := r.Header.Get(common.PrefillPodHeader)

	if prefillPodHostPort == "" {
		s.logger.V(4).Info("images/generations: monolithic execution")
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

	s.logger.V(4).Info("images/generations: encode/denoise disaggregation",
		"encoderTarget", prefillPodHostPort)
	s.runConnectorProtocol(w, r, prefillPodHostPort)
}
