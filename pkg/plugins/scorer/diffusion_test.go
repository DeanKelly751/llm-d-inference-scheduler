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

package scorer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"

	"github.com/llm-d/llm-d-inference-scheduler/pkg/plugins/scorer"
)

func createDiffusionPod(name string, waitingQueue int, kvCacheUsage float64) types.Pod {
	return &types.PodMetrics{
		Pod: &backend.Pod{
			NamespacedName: k8stypes.NamespacedName{Name: name},
			Labels:         map[string]string{},
		},
		MetricsState: &backendmetrics.MetricsState{
			WaitingQueueSize:    waitingQueue,
			KVCacheUsagePercent: kvCacheUsage,
		},
	}
}

func TestDiffusionScorer_IdlePodGetsHighScore(t *testing.T) {
	s := scorer.NewDiffusionScorer(context.Background(), scorer.DiffusionQueueThresholdDefault)
	pods := []types.Pod{
		createDiffusionPod("idle-pod", 0, 0.1),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.8 * 1.0 + 0.2 * 0.9 = 0.98
	assert.InDelta(t, 0.98, score, 0.01)
}

func TestDiffusionScorer_QueueHeavilyWeighted(t *testing.T) {
	s := scorer.NewDiffusionScorer(context.Background(), scorer.DiffusionQueueThresholdDefault)
	pods := []types.Pod{
		createDiffusionPod("queued-pod", 16, 0.0),
		createDiffusionPod("memory-pod", 0, 0.9),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	// queued-pod: 0.8 * 0.5 + 0.2 * 1.0 = 0.6
	// memory-pod: 0.8 * 1.0 + 0.2 * 0.1 = 0.82
	assert.Greater(t, scores[pods[1]], scores[pods[0]],
		"queue depth should dominate over GPU memory for diffusion")
}

func TestDiffusionScorer_LowThreshold(t *testing.T) {
	s := scorer.NewDiffusionScorer(context.Background(), 32)
	pods := []types.Pod{
		createDiffusionPod("full-pod", 32, 0.5),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.8 * 0.0 + 0.2 * 0.5 = 0.1
	assert.InDelta(t, 0.1, score, 0.01)
}
