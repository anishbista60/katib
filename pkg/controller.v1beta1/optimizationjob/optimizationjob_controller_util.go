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
	"fmt"
	"sort"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	experimentsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/experiments/v1beta1"
	optimizationjobsv1alpha1 "github.com/kubeflow/katib/pkg/apis/controller/optimizationjobs/v1alpha1"
	suggestionsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/suggestions/v1beta1"
	trialsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/trials/v1beta1"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/util"
)

const (
	updatePrometheusMetrics        = "update-prometheus-metrics"
	OptimizationJobCreatedReason   = "OptimizationJobCreated"
	OptimizationJobRunningReason   = "OptimizationJobRunning"
	OptimizationJobSucceededReason = "OptimizationJobSucceeded"
	OptimizationJobFailedReason    = "OptimizationJobFailed"
)

func (r *ReconcileOptimizationJob) getTrialInstance(ojInstance *optimizationjobsv1alpha1.OptimizationJob, expInstance *experimentsv1beta1.Experiment, trialAssignment *suggestionsv1beta1.TrialAssignment) (*trialsv1beta1.Trial, error) {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: ojInstance.GetName(), Namespace: ojInstance.GetNamespace()})

	trial := &trialsv1beta1.Trial{}
	trial.Name = trialAssignment.Name
	trial.Namespace = ojInstance.GetNamespace()
	trial.Labels = util.TrialLabels(expInstance)

	if trialAssignment.Labels != nil {
		for k, v := range trialAssignment.Labels {
			trial.Labels[k] = v
		}
	}

	if err := controllerutil.SetControllerReference(ojInstance, trial, r.scheme); err != nil {
		logger.Error(err, "Set controller reference error")
		return nil, err
	}

	trial.Spec.Objective = expInstance.Spec.Objective
	trial.Spec.ParameterAssignments = trialAssignment.ParameterAssignments

	runSpec, err := r.GetRunSpecWithHyperParameters(expInstance, trial.Name, trial.Namespace, trialAssignment.ParameterAssignments)
	if err != nil {
		logger.Error(err, "Fail to get RunSpec from optimizationjob", ojInstance.Name)
		return nil, err
	}

	trial.Spec.RunSpec = runSpec
	if ojInstance.Spec.TrialTemplate != nil {
		trial.Spec.RetainRun = ojInstance.Spec.TrialTemplate.Retain
	}

	if ojInstance.Spec.MetricsCollectorSpec != nil {
		trial.Spec.MetricsCollector = *ojInstance.Spec.MetricsCollectorSpec
	}

	if ojInstance.Spec.TrialTemplate != nil {
		if ojInstance.Spec.TrialTemplate.PrimaryPodLabels != nil {
			trial.Spec.PrimaryPodLabels = ojInstance.Spec.TrialTemplate.PrimaryPodLabels
		}
		if ojInstance.Spec.TrialTemplate.PrimaryContainerName != "" {
			trial.Spec.PrimaryContainerName = ojInstance.Spec.TrialTemplate.PrimaryContainerName
		}
		if ojInstance.Spec.TrialTemplate.SuccessCondition != "" && ojInstance.Spec.TrialTemplate.FailureCondition != "" {
			trial.Spec.SuccessCondition = ojInstance.Spec.TrialTemplate.SuccessCondition
			trial.Spec.FailureCondition = ojInstance.Spec.TrialTemplate.FailureCondition
		}
	}

	return trial, nil
}

func needUpdateFinalizers(oj *optimizationjobsv1alpha1.OptimizationJob) (bool, []string) {
	deleted := !oj.ObjectMeta.DeletionTimestamp.IsZero()
	pendingFinalizers := oj.GetFinalizers()
	contained := false
	for _, elem := range pendingFinalizers {
		if elem == updatePrometheusMetrics {
			contained = true
			break
		}
	}

	if !deleted && !contained {
		finalizers := append(pendingFinalizers, updatePrometheusMetrics)
		return true, finalizers
	}
	if deleted && contained {
		finalizers := []string{}
		for _, pendingFinalizer := range pendingFinalizers {
			if pendingFinalizer != updatePrometheusMetrics {
				finalizers = append(finalizers, pendingFinalizer)
			}
		}
		return true, finalizers
	}
	return false, []string{}
}

func (r *ReconcileOptimizationJob) updateFinalizers(instance *optimizationjobsv1alpha1.OptimizationJob, finalizers []string) (reconcile.Result, error) {
	instance.SetFinalizers(finalizers)
	if err := r.Update(context.TODO(), instance); err != nil {
		return reconcile.Result{}, err
	} else {
		if !instance.ObjectMeta.DeletionTimestamp.IsZero() {
			r.collector.IncreaseExperimentsDeletedCount(instance.Namespace)
		} else {
			r.collector.IncreaseExperimentsCreatedCount(instance.Namespace)
		}
		return reconcile.Result{Requeue: true}, err
	}
}

func (r *ReconcileOptimizationJob) createTrials(instance *optimizationjobsv1alpha1.OptimizationJob, experiment *experimentsv1beta1.Experiment, trialList []trialsv1beta1.Trial, addCount int32) error {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()})
	logger.Info("Reconcile Suggestion", "addCount", addCount)
	trials, err := r.ReconcileSuggestions(experiment, trialList, addCount)
	if err != nil {
		logger.Error(err, "Get suggestions error")
		return err
	}
	var trialNames []string
	for _, trial := range trials {
		trialInstance, err := r.getTrialInstance(instance, experiment, &trial)
		if err != nil {
			logger.Error(err, "Get trial instance error", "trial", trial)
			return err
		}
		if err = r.Create(context.TODO(), trialInstance); err != nil {
			logger.Error(err, "Trial create error", "Trial name", trial.Name)
			continue
		}
		trialNames = append(trialNames, trial.Name)
	}
	if len(trialNames) != 0 {
		logger.Info("Created Trials", "trialNames", trialNames)
	}
	return nil
}

func (r *ReconcileOptimizationJob) deleteTrials(instance *optimizationjobsv1alpha1.OptimizationJob, trials []trialsv1beta1.Trial, expectedDeletions int32) error {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()})

	trialSlice := trials
	sort.Slice(trialSlice, func(i, j int) bool {
		return trialSlice[i].CreationTimestamp.Time.After(trialSlice[j].CreationTimestamp.Time)
	})

	expected := int(expectedDeletions)
	actual := len(trialSlice)
	if actual < expected {
		logger.Info("deleteTrials does not find enough trials, we will delete all trials instead",
			"expectedDeletions", expected, "trials", actual)
		expected = actual
	}
	deletedNames := []string{}
	for i := 0; i < expected; i++ {
		if err := r.Delete(context.TODO(), &trialSlice[i]); err != nil {
			logger.Error(err, "Trial Delete error")
			return err
		}
		deletedNames = append(deletedNames, trialSlice[i].Name)
	}

	timeout := 60 * time.Second
	endTime := time.Now().Add(timeout)

	for _, name := range deletedNames {
		var err error
		for !errors.IsNotFound(err) && time.Now().Before(endTime) {
			err = r.Get(context.TODO(), types.NamespacedName{Name: name, Namespace: instance.GetNamespace()}, &trialsv1beta1.Trial{})
		}
		if !errors.IsNotFound(err) {
			return fmt.Errorf("Unable to delete trials %v, error: %v", deletedNames, err)
		}
	}

	suggestion := &suggestionsv1beta1.Suggestion{}
	err := r.Get(context.TODO(), types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()}, suggestion)
	if err != nil {
		logger.Error(err, "Suggestion Get error")
		return err
	}

	deletedNamesMap := make(map[string]bool)
	for _, name := range deletedNames {
		deletedNamesMap[name] = true
	}
	newTrialAssignment := []suggestionsv1beta1.TrialAssignment{}
	for _, ta := range suggestion.Status.Suggestions {
		if _, ok := deletedNamesMap[ta.Name]; !ok {
			newTrialAssignment = append(newTrialAssignment, ta)
		}
	}

	suggestion.Spec.Requests = int32(len(newTrialAssignment))
	if err := r.UpdateSuggestion(suggestion); err != nil {
		return err
	}

	return nil
}
