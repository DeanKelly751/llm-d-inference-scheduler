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
	// DiffusionScorerType is the type of the diffusion model scorer plugin.
	DiffusionScorerType = "diffusion-scorer"

	// DiffusionQueueThresholdDefault is the default queue threshold for diffusion workloads.
	// Diffusion models run long iterative denoising (20-50 steps) so queue depth
	// is the primary bottleneck signal.
	DiffusionQueueThresholdDefault = 32
)

type diffusionScorerParameters struct {
	QueueThreshold int `json:"queueThreshold"`
}

var _ framework.Scorer = &DiffusionScorer{}

// DiffusionScorerFactory defines the factory function for the DiffusionScorer.
func DiffusionScorerFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	parameters := diffusionScorerParameters{QueueThreshold: DiffusionQueueThresholdDefault}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", DiffusionScorerType, err)
		}
	}
	return NewDiffusionScorer(handle.Context(), parameters.QueueThreshold).WithName(name), nil
}

// DiffusionScorer scores pods for image generation workloads (e.g. Stable Diffusion, FLUX).
// Primary signal: queue depth (denoising is GPU-intensive and long-running).
// Secondary signal: GPU memory (diffusion models hold large latent tensors).
type DiffusionScorer struct {
	typedName      plugins.TypedName
	queueThreshold float64
}

// NewDiffusionScorer creates a new DiffusionScorer instance.
func NewDiffusionScorer(ctx context.Context, queueThreshold int) *DiffusionScorer {
	if queueThreshold <= 0 {
		queueThreshold = DiffusionQueueThresholdDefault
		log.FromContext(ctx).V(logutil.DEFAULT).Info(fmt.Sprintf(
			"Diffusion queueThreshold %d should be positive, using default %d",
			queueThreshold, DiffusionQueueThresholdDefault))
	}
	return &DiffusionScorer{
		typedName:      plugins.TypedName{Type: DiffusionScorerType},
		queueThreshold: float64(queueThreshold),
	}
}

// WithName sets the name of the plugin.
func (s *DiffusionScorer) WithName(name string) *DiffusionScorer {
	s.typedName.Name = name
	return s
}

// TypedName returns the typed name of the plugin.
func (s *DiffusionScorer) TypedName() plugins.TypedName {
	return s.typedName
}

// Score scores pods for diffusion model workloads. Diffusion models run
// iterative denoising (20-50 steps per image) making them GPU-bound with long
// execution times. Queue depth is the dominant signal since each queued request
// represents significant GPU time. GPU memory is secondary since diffusion
// models hold large latent tensors during denoising.
func (s *DiffusionScorer) Score(_ context.Context, _ *types.CycleState, _ *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	scores := make(map[types.Pod]float64, len(pods))

	for _, pod := range pods {
		metrics := pod.GetMetrics()
		queueDepth := float64(metrics.WaitingQueueSize)

		// Queue depth score: lower queue = much higher score
		// Diffusion models are very sensitive to queueing since each request
		// occupies the GPU for seconds (not milliseconds like text tokens)
		var queueScore float64
		if queueDepth >= s.queueThreshold {
			queueScore = 0.0
		} else {
			queueScore = 1.0 - (queueDepth / s.queueThreshold)
		}

		// GPU memory score
		gpuMemScore := 1.0 - metrics.KVCacheUsagePercent

		// Weighted: 80% queue depth (dominant for diffusion), 20% GPU memory
		scores[pod] = 0.8*queueScore + 0.2*gpuMemScore
	}
	return scores
}
