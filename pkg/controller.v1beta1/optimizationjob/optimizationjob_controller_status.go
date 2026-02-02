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

package optimizationjob

import (
	"context"
	"strconv"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	optimizationjobsv1alpha1 "github.com/kubeflow/katib/pkg/apis/controller/optimizationjobs/v1alpha1"
	trialsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/trials/v1beta1"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/consts"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/experiment/util"
)

type updateStatusFunc func(instance *optimizationjobsv1alpha1.OptimizationJob) error

func (r *ReconcileOptimizationJob) updateStatus(instance *optimizationjobsv1alpha1.OptimizationJob) error {
	err := r.Status().Update(context.TODO(), instance)
	if err != nil {
		return err
	}
	return nil
}

// updateOptimizationJobStatus updates the OptimizationJob status based on trials
func (r *ReconcileOptimizationJob) updateOptimizationJobStatus(instance *optimizationjobsv1alpha1.OptimizationJob, trials []trialsv1beta1.Trial) error {
	sts := &instance.Status
	sts.Trials = 0
	sts.RunningTrialList = nil
	sts.PendingTrialList = nil
	sts.FailedTrialList = nil
	sts.SucceededTrialList = nil
	sts.KilledTrialList = nil
	sts.EarlyStoppedTrialList = nil
	sts.MetricsUnavailableTrialList = nil

	sts.TrialsPending = 0
	sts.TrialsRunning = 0
	sts.TrialsSucceeded = 0
	sts.TrialsFailed = 0
	sts.TrialsKilled = 0
	sts.TrialsEarlyStopped = 0
	sts.TrialMetricsUnavailable = 0

	var bestTrialValue float64
	bestTrialIndex := -1
	isObjectiveGoalReached := false

	var objectiveValueGoal float64
	if len(instance.Spec.Objectives) > 0 && instance.Spec.Objectives[0].Goal != nil {
		objectiveValueGoal = *instance.Spec.Objectives[0].Goal
	}

	objectiveType := "maximize"
	if len(instance.Spec.Objectives) > 0 && instance.Spec.Objectives[0].Direction == optimizationjobsv1alpha1.ObjectiveDirectionMinimize {
		objectiveType = "minimize"
	}

	for index, trial := range trials {
		sts.Trials++
		if trial.IsKilled() {
			sts.KilledTrialList = append(sts.KilledTrialList, trial.Name)
			sts.TrialsKilled++
		} else if trial.IsFailed() {
			sts.FailedTrialList = append(sts.FailedTrialList, trial.Name)
			sts.TrialsFailed++
		} else if trial.IsSucceeded() {
			sts.SucceededTrialList = append(sts.SucceededTrialList, trial.Name)
			sts.TrialsSucceeded++
		} else if trial.IsEarlyStopped() {
			sts.EarlyStoppedTrialList = append(sts.EarlyStoppedTrialList, trial.Name)
			sts.TrialsEarlyStopped++
		} else if trial.IsRunning() {
			sts.RunningTrialList = append(sts.RunningTrialList, trial.Name)
			sts.TrialsRunning++
		} else if trial.IsMetricsUnavailable() {
			sts.MetricsUnavailableTrialList = append(sts.MetricsUnavailableTrialList, trial.Name)
			sts.TrialMetricsUnavailable++
		} else {
			sts.PendingTrialList = append(sts.PendingTrialList, trial.Name)
			sts.TrialsPending++
		}

		objectiveMetricValueStr := getObjectiveMetricValue(trial, instance)
		if objectiveMetricValueStr == consts.UnavailableMetricValue {
			continue
		}

		objectiveMetricValue, err := strconv.ParseFloat(objectiveMetricValueStr, 64)
		if err != nil {
			continue
		}

		if bestTrialIndex == -1 {
			bestTrialIndex = index
			bestTrialValue = objectiveMetricValue
		} else {
			if objectiveType == "maximize" {
				if objectiveMetricValue > bestTrialValue {
					bestTrialIndex = index
					bestTrialValue = objectiveMetricValue
				}
			} else {
				if objectiveMetricValue < bestTrialValue {
					bestTrialIndex = index
					bestTrialValue = objectiveMetricValue
				}
			}
		}

		if objectiveValueGoal != 0 {
			if objectiveType == "maximize" {
				if objectiveMetricValue >= objectiveValueGoal {
					isObjectiveGoalReached = true
				}
			} else {
				if objectiveMetricValue <= objectiveValueGoal {
					isObjectiveGoalReached = true
				}
			}
		}
	}

	if bestTrialIndex >= 0 {
		bestTrial := trials[bestTrialIndex]
		sts.CurrentOptimalTrial.BestTrialName = bestTrial.Name
		sts.CurrentOptimalTrial.ParameterAssignments = bestTrial.Spec.ParameterAssignments
		if bestTrial.Status.Observation != nil {
			sts.CurrentOptimalTrial.Observation = *bestTrial.Status.Observation
		}
	}

	if !instance.IsCompleted() {
		UpdateOptimizationJobStatusCondition(r.collector, instance, isObjectiveGoalReached)
	}

	return nil
}

// getObjectiveMetricValue extracts the objective metric value from a trial
func getObjectiveMetricValue(trial trialsv1beta1.Trial, oj *optimizationjobsv1alpha1.OptimizationJob) string {
	if trial.Status.Observation == nil {
		return consts.UnavailableMetricValue
	}

	metricName := ""
	if len(oj.Spec.Objectives) > 0 {
		metricName = oj.Spec.Objectives[0].Metric
	}

	if metricName == "" {
		return consts.UnavailableMetricValue
	}

	for _, metric := range trial.Status.Observation.Metrics {
		if metric.Name == metricName {
			if oj.Spec.Objectives[0].Direction == optimizationjobsv1alpha1.ObjectiveDirectionMaximize {
				return metric.Max
			} else {
				return metric.Min
			}
		}
	}

	return consts.UnavailableMetricValue
}

// UpdateOptimizationJobStatusCondition updates the OptimizationJob condition
func UpdateOptimizationJobStatusCondition(collector *util.ExperimentsCollector, instance *optimizationjobsv1alpha1.OptimizationJob, isObjectiveGoalReached bool) {
	if instance.IsCompleted() {
		return
	}

	now := metav1.Now()
	instance.Status.LastReconcileTime = &now

	if !instance.IsRunning() {
		instance.MarkOptimizationJobStatusRunning(OptimizationJobRunningReason, "OptimizationJob is running")
	}

	maxTrials := int32(0)
	if instance.Spec.TrialConfig != nil && instance.Spec.TrialConfig.NumTrials != nil {
		maxTrials = *instance.Spec.TrialConfig.NumTrials
	}

	maxFailedTrials := int32(0)
	if instance.Spec.TrialConfig != nil && instance.Spec.TrialConfig.MaxFailedTrials != nil {
		maxFailedTrials = *instance.Spec.TrialConfig.MaxFailedTrials
	}

	if isObjectiveGoalReached {
		instance.MarkOptimizationJobStatusSucceeded(OptimizationJobSucceededReason, "Objective goal reached")
		if instance.Status.CompletionTime == nil || instance.Status.CompletionTime.IsZero() {
			now := metav1.Now()
			instance.Status.CompletionTime = &now
		}
		collector.IncreaseExperimentsSucceededCount(instance.Namespace)
		return
	}

	if maxTrials > 0 && instance.Status.TrialsSucceeded >= maxTrials {
		instance.MarkOptimizationJobStatusSucceeded(OptimizationJobSucceededReason, "Max trials reached")
		if instance.Status.CompletionTime == nil || instance.Status.CompletionTime.IsZero() {
			now := metav1.Now()
			instance.Status.CompletionTime = &now
		}
		collector.IncreaseExperimentsSucceededCount(instance.Namespace)
		return
	}

	if maxFailedTrials > 0 && instance.Status.TrialsFailed >= maxFailedTrials {
		instance.MarkOptimizationJobStatusFailed(OptimizationJobFailedReason, "Max failed trials reached")
		if instance.Status.CompletionTime == nil || instance.Status.CompletionTime.IsZero() {
			now := metav1.Now()
			instance.Status.CompletionTime = &now
		}
		collector.IncreaseExperimentsFailedCount(instance.Namespace)
		return
	}
}

