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

func createTTSPod(name string, waitingQueue int, kvCacheUsage float64) types.Pod {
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

func TestTTSScorer_EmptyQueueGetsHighScore(t *testing.T) {
	s := scorer.NewTTSScorer(context.Background(), scorer.TTSQueueThresholdDefault)
	pods := []types.Pod{
		createTTSPod("idle-pod", 0, 0.2),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.7 * 1.0 + 0.3 * 0.8 = 0.94
	assert.InDelta(t, 0.94, score, 0.01, "idle pod should score ~0.94")
}

func TestTTSScorer_FullQueueGetsLowScore(t *testing.T) {
	s := scorer.NewTTSScorer(context.Background(), scorer.TTSQueueThresholdDefault)
	pods := []types.Pod{
		createTTSPod("busy-pod", 100, 0.9),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.7 * 0.0 + 0.3 * 0.1 = 0.03
	assert.InDelta(t, 0.03, score, 0.01, "saturated pod should score ~0.03")
}

func TestTTSScorer_PrefersLeastLoaded(t *testing.T) {
	s := scorer.NewTTSScorer(context.Background(), scorer.TTSQueueThresholdDefault)
	pods := []types.Pod{
		createTTSPod("light-pod", 10, 0.3),
		createTTSPod("heavy-pod", 50, 0.3),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	assert.Greater(t, scores[pods[0]], scores[pods[1]],
		"light-pod should score higher than heavy-pod")
}

func TestTTSScorer_QueueAtThresholdGetsZeroQueueScore(t *testing.T) {
	s := scorer.NewTTSScorer(context.Background(), 64)
	pods := []types.Pod{
		createTTSPod("threshold-pod", 64, 0.0),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.7 * 0.0 + 0.3 * 1.0 = 0.3
	assert.InDelta(t, 0.3, score, 0.01, "pod at queue threshold gets only GPU memory score")
}
