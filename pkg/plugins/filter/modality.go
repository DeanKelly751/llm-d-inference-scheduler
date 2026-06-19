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

package filter

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/llm-d/llm-d-inference-scheduler/pkg/common"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	// ModalityFilterType is the type of the modality-based architecture filter.
	ModalityFilterType = "modality-filter"
)

var _ framework.Filter = &ModalityFilter{}

// ModalityFilterFactory defines the factory function for the ModalityFilter.
func ModalityFilterFactory(name string, _ json.RawMessage, _ plugins.Handle) (plugins.Plugin, error) {
	return NewModalityFilter().WithName(name), nil
}

// ModalityFilter filters pods based on the request path, matching only pods
// whose model-arch label is compatible with the requested modality endpoint.
type ModalityFilter struct {
	typedName plugins.TypedName
}

// NewModalityFilter creates a new ModalityFilter instance.
func NewModalityFilter() *ModalityFilter {
	return &ModalityFilter{
		typedName: plugins.TypedName{Type: ModalityFilterType},
	}
}

// WithName sets the name of the plugin.
func (f *ModalityFilter) WithName(name string) *ModalityFilter {
	f.typedName.Name = name
	return f
}

// TypedName returns the typed name of the plugin.
func (f *ModalityFilter) TypedName() plugins.TypedName {
	return f.typedName
}

// Filter keeps only pods whose model-arch label matches the inferred modality
// from the request path. If the path is not a known multimodal endpoint, all
// pods pass through unfiltered (backward compatible with text workloads).
func (f *ModalityFilter) Filter(_ context.Context, _ *types.CycleState, request *types.LLMRequest, pods []types.Pod) []types.Pod {
	path := request.Headers[common.EnvoyPathHeader]

	// Strip query parameters if present
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		path = path[:idx]
	}

	validArchs, known := common.PathToModelArch[path]
	if !known {
		return pods
	}

	archSet := make(map[string]struct{}, len(validArchs))
	for _, arch := range validArchs {
		archSet[arch] = struct{}{}
	}

	filtered := make([]types.Pod, 0, len(pods))
	for _, pod := range pods {
		archLabel := pod.GetPod().Labels[common.ModelArchLabel]
		if _, ok := archSet[archLabel]; ok {
			filtered = append(filtered, pod)
		}
	}
	return filtered
}
