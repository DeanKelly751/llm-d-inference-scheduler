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

package filter_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"

	"github.com/llm-d/llm-d-inference-scheduler/pkg/common"
	"github.com/llm-d/llm-d-inference-scheduler/pkg/plugins/filter"
)

func createModalityPod(name string, labels map[string]string) types.Pod {
	return &types.PodMetrics{
		Pod: &backend.Pod{
			NamespacedName: k8stypes.NamespacedName{Name: name},
			Labels:         labels,
		},
		MetricsState: &backendmetrics.MetricsState{},
	}
}

func TestModalityFilter_TextPathPassesAll(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("text-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressLLM}),
		createModalityPod("tts-pod", map[string]string{common.ModelArchLabel: common.ModelArchOmniLLM}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{common.EnvoyPathHeader: "/v1/chat/completions"},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 2, "text path should pass all pods through unfiltered")
}

func TestModalityFilter_AudioSpeechFiltersCorrectly(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("omni-pod", map[string]string{common.ModelArchLabel: common.ModelArchOmniLLM}),
		createModalityPod("tts-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressTTS}),
		createModalityPod("text-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressLLM}),
		createModalityPod("diffusion-pod", map[string]string{common.ModelArchLabel: common.ModelArchDiffusion}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{common.EnvoyPathHeader: common.AudioSpeechPath},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 2, "audio/speech should match omni-llm and autoregressive-tts pods")

	var names []string
	for _, pod := range result {
		names = append(names, pod.GetPod().NamespacedName.Name)
	}
	assert.ElementsMatch(t, []string{"omni-pod", "tts-pod"}, names)
}

func TestModalityFilter_QueryParamsStripped(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("omni-pod", map[string]string{common.ModelArchLabel: common.ModelArchOmniLLM}),
		createModalityPod("text-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressLLM}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{common.EnvoyPathHeader: "/v1/audio/speech?model=tts-1"},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 1, "should filter correctly even with query params")
	assert.Equal(t, "omni-pod", result[0].GetPod().NamespacedName.Name)
}

func TestModalityFilter_EmptyPath(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("pod-1", map[string]string{common.ModelArchLabel: common.ModelArchOmniLLM}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 1, "empty path should pass all pods (unknown path = no filtering)")
}

func TestModalityFilter_ImagesGenerationsFiltersDiffusion(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("diffusion-pod", map[string]string{common.ModelArchLabel: common.ModelArchDiffusion}),
		createModalityPod("text-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressLLM}),
		createModalityPod("tts-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressTTS}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{common.EnvoyPathHeader: common.ImagesGenerationsPath},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 1)
	assert.Equal(t, "diffusion-pod", result[0].GetPod().NamespacedName.Name)
}

func TestModalityFilter_TranscriptionsFiltersSTT(t *testing.T) {
	f := filter.NewModalityFilter()
	pods := []types.Pod{
		createModalityPod("stt-pod", map[string]string{common.ModelArchLabel: common.ModelArchEncoderDecSTT}),
		createModalityPod("text-pod", map[string]string{common.ModelArchLabel: common.ModelArchAutoRegressLLM}),
	}
	request := &types.LLMRequest{
		Headers: map[string]string{common.EnvoyPathHeader: common.AudioTranscriptionsPath},
	}

	result := f.Filter(context.Background(), nil, request, pods)
	assert.Len(t, result, 1)
	assert.Equal(t, "stt-pod", result[0].GetPod().NamespacedName.Name)
}
