/*
Copyright 2024 The Kubeflow Authors.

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

package manifest

import (
	"sigs.k8s.io/controller-runtime/pkg/client"

	commonapiv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/common/v1beta1"
	experimentsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/experiments/v1beta1"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/experiment/manifest"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Generator wraps the experiment manifest generator for OptimizationJob use
type Generator interface {
	GetRunSpecWithHyperParameters(experiment *experimentsv1beta1.Experiment, trialName, trialNamespace string, assignments []commonapiv1beta1.ParameterAssignment) (*unstructured.Unstructured, error)
}

// DefaultGenerator wraps the experiment generator
type DefaultGenerator struct {
	client.Client
	experimentGenerator manifest.Generator
}

// New creates a new Generator
func New(c client.Client) Generator {
	return &DefaultGenerator{
		Client:              c,
		experimentGenerator: manifest.New(c),
	}
}

// GetRunSpecWithHyperParameters returns the specification for trial with hyperparameters
func (g *DefaultGenerator) GetRunSpecWithHyperParameters(experiment *experimentsv1beta1.Experiment, trialName, trialNamespace string, assignments []commonapiv1beta1.ParameterAssignment) (*unstructured.Unstructured, error) {
	return g.experimentGenerator.GetRunSpecWithHyperParameters(experiment, trialName, trialNamespace, assignments)
}
