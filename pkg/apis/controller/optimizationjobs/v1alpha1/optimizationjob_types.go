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

package v1alpha1

import (
	common "github.com/kubeflow/katib/pkg/apis/controller/common/v1beta1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// OptimizationJobSpec is the specification of an OptimizationJob.
type OptimizationJobSpec struct {
	// List of objectives to optimize.
	// +listType=map
	// +listMapKey=metric
	Objectives []Objective `json:"objectives,omitempty"`

	// Describes the suggestion algorithm.
	Algorithm *AlgorithmSpec `json:"algorithm,omitempty"`

	// List of hyperparameter search space configurations.
	// +listType=map
	// +listMapKey=name
	SearchSpace []SearchSpaceParameter `json:"searchSpace,omitempty"`

	// Configuration for trial execution.
	TrialConfig *TrialConfig `json:"trialConfig,omitempty"`

	// Template for each trial run. This should be a TrainJob spec.
	TrialTemplate *TrialTemplate `json:"trialTemplate,omitempty"`

	// Describes the specification of the metrics collector
	// For push-based metrics collection, this should use PushCollector kind.
	MetricsCollectorSpec *common.MetricsCollectorSpec `json:"metricsCollectorSpec,omitempty"`
}

// Objective describes an optimization objective.
type Objective struct {
	// Metric name to optimize.
	Metric string `json:"metric,omitempty"`

	// Direction of optimization: "minimize" or "maximize".
	// Defaults to "maximize".
	Direction ObjectiveDirection `json:"direction,omitempty"`

	// Goal value to reach. If specified, optimization stops when goal is reached.
	Goal *float64 `json:"goal,omitempty"`
}

// ObjectiveDirection is the direction of optimization.
type ObjectiveDirection string

const (
	// ObjectiveDirectionMinimize indicates minimization.
	ObjectiveDirectionMinimize ObjectiveDirection = "minimize"
	// ObjectiveDirectionMaximize indicates maximization.
	ObjectiveDirectionMaximize ObjectiveDirection = "maximize"
)

// AlgorithmSpec describes the optimization algorithm.
type AlgorithmSpec struct {
	// Algorithm name (e.g., "random", "bayesian-optimization", "tpe", etc.).
	Name string `json:"name,omitempty"`

	// Key-value pairs representing settings for the algorithm.
	// +listType=map
	// +listMapKey=name
	Settings []AlgorithmSetting `json:"settings,omitempty"`
}

// AlgorithmSetting represents a key-value pair for algorithm settings.
type AlgorithmSetting struct {
	// Name is the setting name.
	Name string `json:"name,omitempty"`

	// Value is the setting value.
	Value string `json:"value,omitempty"`
}

// SearchSpaceParameter describes a hyperparameter in the search space.
type SearchSpaceParameter struct {
	// Name of the parameter.
	Name string `json:"name,omitempty"`

	// Continuous parameter specification.
	Continuous *ContinuousParameter `json:"continuous,omitempty"`

	// Categorical parameter specification.
	Categorical *CategoricalParameter `json:"categorical,omitempty"`

	// Discrete parameter specification (integer values).
	Discrete *DiscreteParameter `json:"discrete,omitempty"`
}

// ContinuousParameter describes a continuous (float) parameter.
type ContinuousParameter struct {
	// Distribution type: "uniform", "loguniform", "normal", "lognormal".
	Distribution DistributionType `json:"distribution,omitempty"`

	// Minimum value.
	Min string `json:"min,omitempty"`

	// Maximum value.
	Max string `json:"max,omitempty"`
}

// CategoricalParameter describes a categorical parameter.
type CategoricalParameter struct {
	// List of possible values.
	Choices []string `json:"choices,omitempty"`
}

// DiscreteParameter describes a discrete (integer) parameter.
type DiscreteParameter struct {
	// Distribution type: "uniform", "loguniform", "normal", "lognormal".
	Distribution DistributionType `json:"distribution,omitempty"`

	// Minimum value.
	Min string `json:"min,omitempty"`

	// Maximum value.
	Max string `json:"max,omitempty"`

	// Step size for discrete values.
	Step string `json:"step,omitempty"`
}

// DistributionType is the type of distribution for continuous/discrete parameters.
type DistributionType string

const (
	DistributionTypeUniform    DistributionType = "uniform"
	DistributionTypeLogUniform DistributionType = "loguniform"
	DistributionTypeNormal     DistributionType = "normal"
	DistributionTypeLogNormal  DistributionType = "lognormal"
)

// TrialConfig describes configuration for trial execution.
type TrialConfig struct {
	// Number of trials to run.
	NumTrials *int32 `json:"num_trials,omitempty"`

	// Number of trials to run in parallel.
	// Defaults to 3.
	ParallelTrials *int32 `json:"parallel_trials,omitempty"`

	// Maximum number of failed trials before marking the optimization job as failed.
	MaxFailedTrials *int32 `json:"max_failed_trials,omitempty"`
}

// TrialTemplate describes the template for each trial.
// The template should be a TrainJob spec.
type TrialTemplate struct {
	// TrialSpec represents trial template in unstructured format.
	// This should be a TrainJob spec.
	TrialSpec *unstructured.Unstructured `json:"trialSpec,omitempty"`

	// Labels that determines if pod needs to be injected by Katib sidecar container.
	// If PrimaryPodLabels is omitted, metrics collector wraps all Trial's pods.
	PrimaryPodLabels map[string]string `json:"primaryPodLabels,omitempty"`

	// Name of training container where actual model training is running.
	PrimaryContainerName string `json:"primaryContainerName,omitempty"`

	// Condition when trial custom resource is succeeded.
	// Condition must be in GJSON format, ref https://github.com/tidwall/gjson.
	SuccessCondition string `json:"successCondition,omitempty"`

	// Condition when trial custom resource is failed.
	// Condition must be in GJSON format, ref https://github.com/tidwall/gjson.
	FailureCondition string `json:"failureCondition,omitempty"`

	// Retain indicates that trial resources must be not cleanup.
	Retain bool `json:"retain,omitempty"`
}

// OptimizationJobStatus is the current status of an OptimizationJob.
type OptimizationJobStatus struct {
	// Represents time when the OptimizationJob was acknowledged by the controller.
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// Represents time when the OptimizationJob was completed.
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`

	// Represents last time when the OptimizationJob was reconciled.
	LastReconcileTime *metav1.Time `json:"lastReconcileTime,omitempty"`

	// List of observed runtime conditions for this OptimizationJob.
	// +listType=map
	// +listMapKey=type
	Conditions []OptimizationJobCondition `json:"conditions,omitempty"`

	// Current optimal trial parameters and observations.
	CurrentOptimalTrial OptimalTrial `json:"currentOptimalTrial,omitempty"`

	// List of trial names which are running.
	// +listType=set
	RunningTrialList []string `json:"runningTrialList,omitempty"`

	// List of trial names which are pending.
	// +listType=set
	PendingTrialList []string `json:"pendingTrialList,omitempty"`

	// List of trial names which have already failed.
	// +listType=set
	FailedTrialList []string `json:"failedTrialList,omitempty"`

	// List of trial names which have already succeeded.
	// +listType=set
	SucceededTrialList []string `json:"succeededTrialList,omitempty"`

	// List of trial names which have been killed.
	// +listType=set
	KilledTrialList []string `json:"killedTrialList,omitempty"`

	// List of trial names which have been early stopped.
	// +listType=set
	EarlyStoppedTrialList []string `json:"earlyStoppedTrialList,omitempty"`

	// List of trial names which have been metrics unavailable.
	// +listType=set
	MetricsUnavailableTrialList []string `json:"metricsUnavailableTrialList,omitempty"`

	// Trials is the total number of trials owned by the optimization job.
	Trials int32 `json:"trials,omitempty"`

	// How many trials have succeeded.
	TrialsSucceeded int32 `json:"trialsSucceeded,omitempty"`

	// How many trials have failed.
	TrialsFailed int32 `json:"trialsFailed,omitempty"`

	// How many trials have been killed.
	TrialsKilled int32 `json:"trialsKilled,omitempty"`

	// How many trials are currently pending.
	TrialsPending int32 `json:"trialsPending,omitempty"`

	// How many trials are currently running.
	TrialsRunning int32 `json:"trialsRunning,omitempty"`

	// How many trials are currently early stopped.
	TrialsEarlyStopped int32 `json:"trialsEarlyStopped,omitempty"`

	// How many trials are currently metrics unavailable.
	TrialMetricsUnavailable int32 `json:"trialMetricsUnavailable,omitempty"`
}

// OptimizationJobCondition describes the state of the optimization job at a certain point.
// +k8s:deepcopy-gen=true
type OptimizationJobCondition struct {
	// Type of optimization job condition.
	Type OptimizationJobConditionType `json:"type"`

	// Status of the condition, one of True, False, Unknown.
	Status v1.ConditionStatus `json:"status"`

	// The reason for the condition's last transition.
	Reason string `json:"reason,omitempty"`

	// A human readable message indicating details about the transition.
	Message string `json:"message,omitempty"`

	// The last time this condition was updated.
	LastUpdateTime metav1.Time `json:"lastUpdateTime,omitempty"`

	// Last time the condition transitioned from one status to another.
	LastTransitionTime metav1.Time `json:"lastTransitionTime,omitempty"`
}

// OptimizationJobConditionType defines the state of an OptimizationJob.
type OptimizationJobConditionType string

const (
	OptimizationJobCreated   OptimizationJobConditionType = "Created"
	OptimizationJobRunning   OptimizationJobConditionType = "Running"
	OptimizationJobSucceeded OptimizationJobConditionType = "Succeeded"
	OptimizationJobFailed    OptimizationJobConditionType = "Failed"
)

// OptimalTrial is the metrics and assignments of the best trial.
type OptimalTrial struct {
	// BestTrialName is the name of the best trial.
	BestTrialName string `json:"bestTrialName,omitempty"`

	// Key-value pairs for hyperparameters and assignment values.
	// +listType=map
	// +listMapKey=name
	ParameterAssignments []common.ParameterAssignment `json:"parameterAssignments,omitempty"`

	// Observation for this trial.
	Observation common.Observation `json:"observation,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +k8s:deepcopy-gen=true

// OptimizationJob is the Schema for the optimizationjobs API.
// +k8s:openapi-gen=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:path=optimizationjobs,shortName=optjob;optjobs,scope=Namespaced
// +kubebuilder:printcolumn:name="Trials",type=integer,JSONPath=.status.trials
// +kubebuilder:printcolumn:name="Succeeded",type=integer,JSONPath=.status.trialsSucceeded
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=.status.trialsFailed
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=.metadata.creationTimestamp
type OptimizationJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   OptimizationJobSpec   `json:"spec,omitempty"`
	Status OptimizationJobStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +k8s:deepcopy-gen=true

// OptimizationJobList contains a list of OptimizationJob
type OptimizationJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OptimizationJob `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OptimizationJob{}, &OptimizationJobList{})
}
