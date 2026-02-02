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
	"errors"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func getCondition(oj *OptimizationJob, condType OptimizationJobConditionType) *OptimizationJobCondition {
	if oj.Status.Conditions != nil {
		for _, condition := range oj.Status.Conditions {
			if condition.Type == condType {
				return &condition
			}
		}
	}
	return nil
}

func hasCondition(oj *OptimizationJob, condType OptimizationJobConditionType) bool {
	cond := getCondition(oj, condType)
	if cond != nil && cond.Status == v1.ConditionTrue {
		return true
	}
	return false
}

func (oj *OptimizationJob) removeCondition(condType OptimizationJobConditionType) {
	var newConditions []OptimizationJobCondition
	for _, c := range oj.Status.Conditions {
		if c.Type == condType {
			continue
		}
		newConditions = append(newConditions, c)
	}
	oj.Status.Conditions = newConditions
}

func newCondition(conditionType OptimizationJobConditionType, status v1.ConditionStatus, reason, message string) OptimizationJobCondition {
	return OptimizationJobCondition{
		Type:               conditionType,
		Status:             status,
		LastUpdateTime:     metav1.Now(),
		LastTransitionTime: metav1.Now(),
		Reason:             reason,
		Message:            message,
	}
}

func (oj *OptimizationJob) IsCreated() bool {
	return hasCondition(oj, OptimizationJobCreated)
}

func (oj *OptimizationJob) IsSucceeded() bool {
	return hasCondition(oj, OptimizationJobSucceeded)
}

func (oj *OptimizationJob) IsFailed() bool {
	return hasCondition(oj, OptimizationJobFailed)
}

func (oj *OptimizationJob) IsRunning() bool {
	return hasCondition(oj, OptimizationJobRunning)
}

func (oj *OptimizationJob) IsCompleted() bool {
	return oj.IsSucceeded() || oj.IsFailed()
}

func (oj *OptimizationJob) GetLastConditionType() (OptimizationJobConditionType, error) {
	if len(oj.Status.Conditions) > 0 {
		return oj.Status.Conditions[len(oj.Status.Conditions)-1].Type, nil
	}
	return "", errors.New("OptimizationJob doesn't have any condition")
}

func (oj *OptimizationJob) setCondition(conditionType OptimizationJobConditionType, status v1.ConditionStatus, reason, message string) {
	newCond := newCondition(conditionType, status, reason, message)
	currentCond := getCondition(oj, conditionType)
	// Do nothing if condition doesn't change
	if currentCond != nil && currentCond.Status == newCond.Status && currentCond.Reason == newCond.Reason {
		return
	}

	// Do not update lastTransitionTime if the status of the condition doesn't change.
	if currentCond != nil && currentCond.Status == newCond.Status {
		newCond.LastTransitionTime = currentCond.LastTransitionTime
	}

	oj.removeCondition(conditionType)
	oj.Status.Conditions = append(oj.Status.Conditions, newCond)
}

func (oj *OptimizationJob) MarkOptimizationJobStatusCreated(reason, message string) {
	oj.setCondition(OptimizationJobCreated, v1.ConditionTrue, reason, message)
}

func (oj *OptimizationJob) MarkOptimizationJobStatusRunning(reason, message string) {
	oj.setCondition(OptimizationJobRunning, v1.ConditionTrue, reason, message)
}

func (oj *OptimizationJob) MarkOptimizationJobStatusSucceeded(reason, message string) {
	currentCond := getCondition(oj, OptimizationJobRunning)
	if currentCond != nil {
		oj.setCondition(OptimizationJobRunning, v1.ConditionFalse, currentCond.Reason, currentCond.Message)
	}
	oj.setCondition(OptimizationJobSucceeded, v1.ConditionTrue, reason, message)
}

func (oj *OptimizationJob) MarkOptimizationJobStatusFailed(reason, message string) {
	currentCond := getCondition(oj, OptimizationJobRunning)
	if currentCond != nil {
		oj.setCondition(OptimizationJobRunning, v1.ConditionFalse, currentCond.Reason, currentCond.Message)
	}
	oj.setCondition(OptimizationJobFailed, v1.ConditionTrue, reason, message)
}
