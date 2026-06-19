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

package scorer

import (
	"context"
	"encoding/json"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	// STTScorerType is the type of the STT scorer plugin.
	STTScorerType = "stt-scorer"

	// STTQueueThresholdDefault is the default queue threshold for STT workloads.
	STTQueueThresholdDefault = 96
)

type sttScorerParameters struct {
	QueueThreshold int `json:"queueThreshold"`
}

var _ framework.Scorer = &STTScorer{}

// STTScorerFactory defines the factory function for the STTScorer.
func STTScorerFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	parameters := sttScorerParameters{QueueThreshold: STTQueueThresholdDefault}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", STTScorerType, err)
		}
	}
	return NewSTTScorer(handle.Context(), parameters.QueueThreshold).WithName(name), nil
}

// STTScorer scores pods for speech-to-text workloads (e.g. Whisper).
// Primary signal: queue depth (encoder batching is the key optimisation).
// Secondary signal: encoder batch headroom estimated via active request count.
type STTScorer struct {
	typedName      plugins.TypedName
	queueThreshold float64
}

// NewSTTScorer creates a new STT scorer instance.
func NewSTTScorer(ctx context.Context, queueThreshold int) *STTScorer {
	if queueThreshold <= 0 {
		queueThreshold = STTQueueThresholdDefault
		log.FromContext(ctx).V(logutil.DEFAULT).Info(fmt.Sprintf(
			"STT queueThreshold %d should be positive, using default %d",
			queueThreshold, STTQueueThresholdDefault))
	}
	return &STTScorer{
		typedName:      plugins.TypedName{Type: STTScorerType},
		queueThreshold: float64(queueThreshold),
	}
}

// WithName sets the name of the plugin.
func (s *STTScorer) WithName(name string) *STTScorer {
	s.typedName.Name = name
	return s
}

// TypedName returns the typed name of the plugin.
func (s *STTScorer) TypedName() plugins.TypedName {
	return s.typedName
}

// Score scores pods for STT workloads. Encoder-decoder models like Whisper
// benefit most from encoder batching — pods with lower queue depth have more
// headroom for batching incoming encoder work. The scoring favours pods that
// can absorb additional encoder work without queueing.
func (s *STTScorer) Score(_ context.Context, _ *types.CycleState, _ *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	scores := make(map[types.Pod]float64, len(pods))

	for _, pod := range pods {
		metrics := pod.GetMetrics()
		queueDepth := float64(metrics.WaitingQueueSize)
		activeRequests := float64(metrics.RunningQueueSize)

		// Queue depth score: lower queue = higher score (more encoder batch headroom)
		var queueScore float64
		if queueDepth >= s.queueThreshold {
			queueScore = 0.0
		} else {
			queueScore = 1.0 - (queueDepth / s.queueThreshold)
		}

		// Active request score: fewer active requests = more encoder batch capacity
		var activeScore float64
		if activeRequests >= s.queueThreshold {
			activeScore = 0.0
		} else {
			activeScore = 1.0 - (activeRequests / s.queueThreshold)
		}

		// Weighted: 60% queue depth, 40% active requests (encoder headroom proxy)
		scores[pod] = 0.6*queueScore + 0.4*activeScore
	}
	return scores
}
