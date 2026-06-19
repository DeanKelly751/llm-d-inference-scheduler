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
	// TTSScorerType is the type of the TTS scorer plugin.
	TTSScorerType = "tts-scorer"

	// TTSQueueThresholdDefault is the default queue threshold for TTS workloads.
	// TTS workloads are latency-sensitive so the threshold is lower than text.
	TTSQueueThresholdDefault = 64
)

type ttsScorerParameters struct {
	QueueThreshold int `json:"queueThreshold"`
}

var _ framework.Scorer = &TTSScorer{}

// TTSScorerFactory defines the factory function for the TTSScorer.
func TTSScorerFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	parameters := ttsScorerParameters{QueueThreshold: TTSQueueThresholdDefault}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", TTSScorerType, err)
		}
	}
	return NewTTSScorer(handle.Context(), parameters.QueueThreshold).WithName(name), nil
}

// TTSScorer scores pods for text-to-speech workloads.
// Primary signal: queue depth (TTS is latency-sensitive, prefer least-loaded pods).
// Secondary signal: GPU memory pressure.
type TTSScorer struct {
	typedName      plugins.TypedName
	queueThreshold float64
}

// NewTTSScorer creates a new TTS scorer instance.
func NewTTSScorer(ctx context.Context, queueThreshold int) *TTSScorer {
	if queueThreshold <= 0 {
		queueThreshold = TTSQueueThresholdDefault
		log.FromContext(ctx).V(logutil.DEFAULT).Info(fmt.Sprintf(
			"TTS queueThreshold %d should be positive, using default %d",
			queueThreshold, TTSQueueThresholdDefault))
	}
	return &TTSScorer{
		typedName:      plugins.TypedName{Type: TTSScorerType},
		queueThreshold: float64(queueThreshold),
	}
}

// WithName sets the name of the plugin.
func (s *TTSScorer) WithName(name string) *TTSScorer {
	s.typedName.Name = name
	return s
}

// TypedName returns the typed name of the plugin.
func (s *TTSScorer) TypedName() plugins.TypedName {
	return s.typedName
}

// Score scores pods for TTS workloads. Pods with lower queue depth get higher
// scores since TTS is latency-sensitive and dominated by the decode phase.
// The scoring formula weights queue depth heavily (70%) with a secondary
// consideration for GPU memory utilisation (30%).
func (s *TTSScorer) Score(_ context.Context, _ *types.CycleState, _ *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	scores := make(map[types.Pod]float64, len(pods))

	for _, pod := range pods {
		metrics := pod.GetMetrics()
		queueDepth := float64(metrics.WaitingQueueSize)

		// Queue depth score: lower queue = higher score
		var queueScore float64
		if queueDepth >= s.queueThreshold {
			queueScore = 0.0
		} else {
			queueScore = 1.0 - (queueDepth / s.queueThreshold)
		}

		// GPU memory score: lower utilisation = higher score
		gpuMemScore := 1.0 - metrics.KVCacheUsagePercent

		// Weighted combination: 70% queue depth, 30% GPU memory
		scores[pod] = 0.7*queueScore + 0.3*gpuMemScore
	}
	return scores
}
