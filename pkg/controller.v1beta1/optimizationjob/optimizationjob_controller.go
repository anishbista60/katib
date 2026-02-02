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

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	commonapiv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/common/v1beta1"
	experimentsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/experiments/v1beta1"
	optimizationjobsv1alpha1 "github.com/kubeflow/katib/pkg/apis/controller/optimizationjobs/v1alpha1"
	suggestionsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/suggestions/v1beta1"
	trialsv1beta1 "github.com/kubeflow/katib/pkg/apis/controller/trials/v1beta1"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/consts"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/experiment/suggestion"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/experiment/util"
	"github.com/kubeflow/katib/pkg/controller.v1beta1/optimizationjob/manifest"
)

const (
	// ControllerName is the controller name.
	ControllerName = "optimizationjob-controller"
)

var (
	log = logf.Log.WithName(ControllerName)
)

// Add creates a new OptimizationJob Controller and adds it to the Manager with default RBAC.
func Add(mgr manager.Manager) error {
	return add(mgr, newReconciler(mgr))
}

// newReconciler returns a new reconcile.Reconciler
func newReconciler(mgr manager.Manager) reconcile.Reconciler {
	r := &ReconcileOptimizationJob{
		Client:   mgr.GetClient(),
		scheme:   mgr.GetScheme(),
		recorder: mgr.GetEventRecorderFor(ControllerName),
	}
	r.Suggestion = suggestion.New(mgr.GetScheme(), mgr.GetClient())
	r.Generator = manifest.New(r.Client)
	r.updateStatusHandler = r.updateStatus
	r.collector = util.NewExpsCollector(mgr.GetCache(), metrics.Registry)
	return r
}

// add adds a new Controller to mgr with r as the reconcile.Reconciler
func add(mgr manager.Manager, r reconcile.Reconciler) error {
	// Create a new controller
	c, err := controller.New("optimizationjob-controller", mgr, controller.Options{Reconciler: r})
	if err != nil {
		log.Error(err, "Failed to create optimizationjob controller")
		return err
	}

	if err = addWatch(mgr, c); err != nil {
		log.Error(err, "addWatch failed")
		return err
	}

	log.Info("OptimizationJob controller created")
	return nil
}

// addWatch adds watches for OptimizationJob and related resources
func addWatch(mgr manager.Manager, c controller.Controller) error {
	// Watch for changes to OptimizationJob
	err := c.Watch(source.Kind[*optimizationjobsv1alpha1.OptimizationJob](
		mgr.GetCache(), &optimizationjobsv1alpha1.OptimizationJob{},
		&handler.TypedEnqueueRequestForObject[*optimizationjobsv1alpha1.OptimizationJob]{},
	))
	if err != nil {
		log.Error(err, "OptimizationJob watch failed")
		return err
	}

	// Watch for trials for the optimization jobs
	if err = c.Watch(source.Kind[*trialsv1beta1.Trial](
		mgr.GetCache(), &trialsv1beta1.Trial{},
		handler.TypedEnqueueRequestForOwner[*trialsv1beta1.Trial](
			mgr.GetScheme(), mgr.GetRESTMapper(), &optimizationjobsv1alpha1.OptimizationJob{}, handler.OnlyControllerOwner(),
		),
	)); err != nil {
		log.Error(err, "Trial watch failed")
		return err
	}

	// Watch for suggestions for the optimization jobs
	if err = c.Watch(source.Kind[*suggestionsv1beta1.Suggestion](
		mgr.GetCache(), &suggestionsv1beta1.Suggestion{},
		handler.TypedEnqueueRequestForOwner[*suggestionsv1beta1.Suggestion](
			mgr.GetScheme(), mgr.GetRESTMapper(), &optimizationjobsv1alpha1.OptimizationJob{}, handler.OnlyControllerOwner(),
		),
	)); err != nil {
		log.Error(err, "Suggestion watch failed")
		return err
	}

	return nil
}

var _ reconcile.Reconciler = &ReconcileOptimizationJob{}

// ReconcileOptimizationJob reconciles an OptimizationJob object
type ReconcileOptimizationJob struct {
	client.Client
	scheme   *runtime.Scheme
	recorder record.EventRecorder

	suggestion.Suggestion
	manifest.Generator
	updateStatusHandler updateStatusFunc
	collector           *util.ExperimentsCollector
}

// ReconcileSuggestions gets or creates the suggestion if needed.
func (r *ReconcileOptimizationJob) ReconcileSuggestions(instance *experimentsv1beta1.Experiment, trialList []trialsv1beta1.Trial, addCount int32) ([]suggestionsv1beta1.TrialAssignment, error) {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()})
	var assignments []suggestionsv1beta1.TrialAssignment
	currentCount := int32(len(trialList))
	incompleteEarlyStoppingCount := int32(0)
	trialNames := map[string]bool{}
	for _, trial := range trialList {
		trialNames[trial.Name] = true

		if !trial.IsObservationAvailable() && trial.IsEarlyStopped() {
			incompleteEarlyStoppingCount += 1
		}
	}

	suggestionRequestsCount := currentCount + addCount - incompleteEarlyStoppingCount

	logger.Info("GetOrCreateSuggestion", "name", instance.Name, "Suggestion Requests", suggestionRequestsCount)
	original, err := r.GetOrCreateSuggestion(instance, suggestionRequestsCount)
	if err != nil {
		logger.Error(err, "GetOrCreateSuggestion failed", "name", instance.Name, "Suggestion Requests", suggestionRequestsCount)
		return nil, err
	} else {
		if original != nil {
			if original.IsFailed() {
				msg := "Suggestion has failed"
				// Note: We don't mark OptimizationJob as failed here, that's handled in status update
				logger.Error(nil, msg)
			} else {
				suggestion := original.DeepCopy()
				if len(suggestion.Status.Suggestions) > int(currentCount) {
					suggestions := suggestion.Status.Suggestions
					for _, suggestion := range suggestions {
						if !trialNames[suggestion.Name] {
							assignments = append(assignments, suggestion)
						}
					}
				}
				if suggestion.Spec.Requests != suggestionRequestsCount {
					suggestion.Spec.Requests = suggestionRequestsCount
					if err := r.UpdateSuggestion(suggestion); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	return assignments, nil
}

// Reconcile reads that state of the cluster for an OptimizationJob object and makes changes based on the state read
// and what is in the OptimizationJob.Spec
// +kubebuilder:rbac:groups=optimizer.kubeflow.org,resources=optimizationjobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=optimizer.kubeflow.org,resources=optimizationjobs/status,verbs=get;update;patch
func (r *ReconcileOptimizationJob) Reconcile(ctx context.Context, request reconcile.Request) (reconcile.Result, error) {
	logger := log.WithValues("OptimizationJob", request.NamespacedName)

	// Fetch the OptimizationJob instance
	original := &optimizationjobsv1alpha1.OptimizationJob{}
	err := r.Get(ctx, request.NamespacedName, original)
	if err != nil {
		if apierrors.IsNotFound(err) {
			// Object not found, return
			return reconcile.Result{}, nil
		}
		// Error reading the object - requeue the request.
		logger.Error(err, "OptimizationJob Get error")
		return reconcile.Result{}, err
	}

	instance := original.DeepCopy()

	if needUpdate, finalizers := needUpdateFinalizers(instance); needUpdate {
		return r.updateFinalizers(instance, finalizers)
	}

	if !instance.IsCreated() {
		if instance.Status.StartTime == nil {
			now := metav1.Now()
			instance.Status.StartTime = &now
		}
		if instance.Status.CompletionTime == nil {
			instance.Status.CompletionTime = &metav1.Time{}
		}
		msg := "OptimizationJob is created"
		instance.MarkOptimizationJobStatusCreated(OptimizationJobCreatedReason, msg)
	} else {
		err := r.ReconcileOptimizationJob(instance)
		if err != nil {
			logger.Error(err, "Reconcile optimizationjob error")
			r.recorder.Eventf(instance,
				corev1.EventTypeWarning, consts.ReconcileErrorReason,
				"Failed to reconcile: %v", err)
			return reconcile.Result{}, err
		}
	}

	if !equality.Semantic.DeepEqual(original.Status, instance.Status) {
		err = r.updateStatusHandler(instance)
		if err != nil {
			logger.Info("Update optimizationjob instance status failed, reconcile requeued", "err", err)
			return reconcile.Result{
				Requeue: true,
			}, nil
		}
	}

	return reconcile.Result{}, nil
}

// ReconcileOptimizationJob is the main reconcile loop.
func (r *ReconcileOptimizationJob) ReconcileOptimizationJob(instance *optimizationjobsv1alpha1.OptimizationJob) error {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()})

	// Convert OptimizationJob to Experiment for internal processing
	experiment, err := r.convertToExperiment(instance)
	if err != nil {
		logger.Error(err, "Failed to convert OptimizationJob to Experiment")
		return err
	}

	// Get trials
	trials := &trialsv1beta1.TrialList{}
	labels := map[string]string{consts.LabelExperimentName: instance.Name}
	if err := r.List(context.TODO(), trials, client.InNamespace(instance.Namespace), client.MatchingLabels(labels)); err != nil {
		logger.Error(err, "Trial List error")
		return err
	}

	// Update status based on trials
	if len(trials.Items) > 0 {
		if err := r.updateOptimizationJobStatus(instance, trials.Items); err != nil {
			logger.Error(err, "Update optimizationjob status error")
			return err
		}
	}

	// Reconcile trials if not completed
	reconcileRequired := !instance.IsCompleted()
	if reconcileRequired {
		return r.ReconcileTrials(instance, experiment, trials.Items)
	}

	return nil
}

// ReconcileTrials syncs trials for the optimization job.
func (r *ReconcileOptimizationJob) ReconcileTrials(instance *optimizationjobsv1alpha1.OptimizationJob, experiment *experimentsv1beta1.Experiment, trials []trialsv1beta1.Trial) error {
	logger := log.WithValues("OptimizationJob", types.NamespacedName{Name: instance.GetName(), Namespace: instance.GetNamespace()})

	parallelCount := int32(3) // default
	if instance.Spec.TrialConfig != nil && instance.Spec.TrialConfig.ParallelTrials != nil {
		parallelCount = *instance.Spec.TrialConfig.ParallelTrials
	}

	activeCount := instance.Status.TrialsPending + instance.Status.TrialsRunning
	completedCount := instance.Status.TrialsSucceeded + instance.Status.TrialsFailed + instance.Status.TrialsKilled + instance.Status.TrialsEarlyStopped

	maxTrials := int32(0)
	if instance.Spec.TrialConfig != nil && instance.Spec.TrialConfig.NumTrials != nil {
		maxTrials = *instance.Spec.TrialConfig.NumTrials
	}

	if activeCount > parallelCount {
		deleteCount := activeCount - parallelCount
		if deleteCount > 0 {
			logger.Info("DeleteTrials", "deleteCount", deleteCount)
			if err := r.deleteTrials(instance, trials, deleteCount); err != nil {
				logger.Error(err, "Delete trials error")
				return err
			}
		}
	} else if activeCount < parallelCount {
		var requiredActiveCount int32
		if maxTrials == 0 {
			requiredActiveCount = parallelCount
		} else {
			requiredActiveCount = maxTrials - completedCount
			if requiredActiveCount > parallelCount {
				requiredActiveCount = parallelCount
			}
		}

		addCount := requiredActiveCount - activeCount
		if addCount < 0 {
			logger.Info("Invalid setting", "requiredActiveCount", requiredActiveCount, "MaxTrialCount",
				maxTrials, "CompletedCount", completedCount)
			addCount = 0
		}

		logger.Info("Statistics",
			"requiredActiveCount", requiredActiveCount,
			"parallelCount", parallelCount,
			"activeCount", activeCount,
			"completedCount", completedCount,
		)

		if addCount > 0 {
			if err := r.createTrials(instance, experiment, trials, addCount); err != nil {
				logger.Error(err, "Create trials error")
				return err
			}
		}
	}

	return nil
}

// convertToExperiment converts OptimizationJob to Experiment for internal processing
func (r *ReconcileOptimizationJob) convertToExperiment(oj *optimizationjobsv1alpha1.OptimizationJob) (*experimentsv1beta1.Experiment, error) {
	exp := &experimentsv1beta1.Experiment{}
	exp.Name = oj.Name
	exp.Namespace = oj.Namespace

	// Convert objectives
	if len(oj.Spec.Objectives) > 0 {
		primaryObj := oj.Spec.Objectives[0]
		exp.Spec.Objective = &commonapiv1beta1.ObjectiveSpec{
			ObjectiveMetricName: primaryObj.Metric,
		}
		if primaryObj.Direction == optimizationjobsv1alpha1.ObjectiveDirectionMinimize {
			exp.Spec.Objective.Type = commonapiv1beta1.ObjectiveTypeMinimize
		} else {
			exp.Spec.Objective.Type = commonapiv1beta1.ObjectiveTypeMaximize
		}
		exp.Spec.Objective.Goal = primaryObj.Goal
	}

	// Convert algorithm
	if oj.Spec.Algorithm != nil {
		exp.Spec.Algorithm = &commonapiv1beta1.AlgorithmSpec{
			AlgorithmName: oj.Spec.Algorithm.Name,
		}
		for _, setting := range oj.Spec.Algorithm.Settings {
			exp.Spec.Algorithm.AlgorithmSettings = append(exp.Spec.Algorithm.AlgorithmSettings, commonapiv1beta1.AlgorithmSetting{
				Name:  setting.Name,
				Value: setting.Value,
			})
		}
	}

	// Convert search space to parameters
	for _, param := range oj.Spec.SearchSpace {
		paramSpec := experimentsv1beta1.ParameterSpec{
			Name: param.Name,
		}

		if param.Continuous != nil {
			paramSpec.ParameterType = experimentsv1beta1.ParameterTypeDouble
			paramSpec.FeasibleSpace = experimentsv1beta1.FeasibleSpace{
				Min:          param.Continuous.Min,
				Max:          param.Continuous.Max,
				Distribution: experimentsv1beta1.Distribution(param.Continuous.Distribution),
			}
		} else if param.Categorical != nil {
			paramSpec.ParameterType = experimentsv1beta1.ParameterTypeCategorical
			paramSpec.FeasibleSpace = experimentsv1beta1.FeasibleSpace{
				List: param.Categorical.Choices,
			}
		} else if param.Discrete != nil {
			paramSpec.ParameterType = experimentsv1beta1.ParameterTypeInt
			paramSpec.FeasibleSpace = experimentsv1beta1.FeasibleSpace{
				Min:          param.Discrete.Min,
				Max:          param.Discrete.Max,
				Step:         param.Discrete.Step,
				Distribution: experimentsv1beta1.Distribution(param.Discrete.Distribution),
			}
		}

		exp.Spec.Parameters = append(exp.Spec.Parameters, paramSpec)
	}

	// Convert trial config
	if oj.Spec.TrialConfig != nil {
		if oj.Spec.TrialConfig.ParallelTrials != nil {
			exp.Spec.ParallelTrialCount = oj.Spec.TrialConfig.ParallelTrials
		}
		if oj.Spec.TrialConfig.NumTrials != nil {
			exp.Spec.MaxTrialCount = oj.Spec.TrialConfig.NumTrials
		}
		if oj.Spec.TrialConfig.MaxFailedTrials != nil {
			exp.Spec.MaxFailedTrialCount = oj.Spec.TrialConfig.MaxFailedTrials
		}
	}

	// Convert trial template
	if oj.Spec.TrialTemplate != nil {
		exp.Spec.TrialTemplate = &experimentsv1beta1.TrialTemplate{
			Retain: oj.Spec.TrialTemplate.Retain,
		}
		if oj.Spec.TrialTemplate.TrialSpec != nil {
			exp.Spec.TrialTemplate.TrialSpec = oj.Spec.TrialTemplate.TrialSpec
		}
		exp.Spec.TrialTemplate.PrimaryPodLabels = oj.Spec.TrialTemplate.PrimaryPodLabels
		exp.Spec.TrialTemplate.PrimaryContainerName = oj.Spec.TrialTemplate.PrimaryContainerName
		exp.Spec.TrialTemplate.SuccessCondition = oj.Spec.TrialTemplate.SuccessCondition
		exp.Spec.TrialTemplate.FailureCondition = oj.Spec.TrialTemplate.FailureCondition

		// Create trial parameters from search space
		for _, param := range oj.Spec.SearchSpace {
			exp.Spec.TrialTemplate.TrialParameters = append(exp.Spec.TrialTemplate.TrialParameters, experimentsv1beta1.TrialParameterSpec{
				Name:      param.Name,
				Reference: fmt.Sprintf("${searchSpace.%s}", param.Name),
			})
		}
	}

	// Convert metrics collector
	if oj.Spec.MetricsCollectorSpec != nil {
		exp.Spec.MetricsCollectorSpec = oj.Spec.MetricsCollectorSpec
	}

	return exp, nil
}
