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

func createSTTPod(name string, waitingQueue int, runningQueue int) types.Pod {
	return &types.PodMetrics{
		Pod: &backend.Pod{
			NamespacedName: k8stypes.NamespacedName{Name: name},
			Labels:         map[string]string{},
		},
		MetricsState: &backendmetrics.MetricsState{
			WaitingQueueSize: waitingQueue,
			RunningQueueSize: runningQueue,
		},
	}
}

func TestSTTScorer_IdlePodGetsHighScore(t *testing.T) {
	s := scorer.NewSTTScorer(context.Background(), scorer.STTQueueThresholdDefault)
	pods := []types.Pod{
		createSTTPod("idle-pod", 0, 0),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	// 0.6 * 1.0 + 0.4 * 1.0 = 1.0
	assert.InDelta(t, 1.0, score, 0.01)
}

func TestSTTScorer_PrefersLessActiveRequests(t *testing.T) {
	s := scorer.NewSTTScorer(context.Background(), scorer.STTQueueThresholdDefault)
	pods := []types.Pod{
		createSTTPod("low-active", 10, 5),
		createSTTPod("high-active", 10, 50),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	assert.Greater(t, scores[pods[0]], scores[pods[1]],
		"pod with fewer active requests should score higher (more encoder batch headroom)")
}

func TestSTTScorer_SaturatedPodGetsLowScore(t *testing.T) {
	s := scorer.NewSTTScorer(context.Background(), scorer.STTQueueThresholdDefault)
	pods := []types.Pod{
		createSTTPod("saturated-pod", 100, 100),
	}

	scores := s.Score(context.Background(), nil, nil, pods)
	score := scores[pods[0]]
	assert.InDelta(t, 0.0, score, 0.01, "fully saturated pod should score ~0")
}
