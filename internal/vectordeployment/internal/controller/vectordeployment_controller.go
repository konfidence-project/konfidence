package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/go-logr/logr"
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/pkg/collection"
	pkgctrl "github.com/konfidence-project/konfidence/pkg/controller"
	"github.com/konfidence-project/konfidence/pkg/observability"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

const (
	defaultArtifactManifestPollInterval                 = 5 * time.Second
	defaultArtifactManifestDownloadTimeout              = 2 * time.Minute
	VectorDeploymentControllerName                      = "vector-deployment-controller"
	MaxLabelSize                                        = 63
	DefaultArtifactManifestDownloadsPerVectorDeployment = 8
	DefaultGlobalArtifactManifestDownloads              = 32
	MaxParallelArtifactManifestDownloads                = 128
)

// errArtifactDeploymentCollision signals that a deterministic ArtifactDeployment name collided with a
// different artifact and its collisionCount salt was bumped. It is not a reconcile failure: the caller
// persists the bumped salt and requeues cleanly (no error backoff) so the next reconcile deploys under
// the re-salted name.
var errArtifactDeploymentCollision = errors.New("artifact deployment name collision; salt bumped, requeueing")

// PerProjectAdapterFunc builds a per-reconcile VectorOcmPort from the owning
// project's name, its namespace, and its OCMCryptoConfig.
type PerProjectAdapterFunc func(ctx context.Context, projectName, projectNamespace string, cfg *konfidence.OCMCryptoConfig) (VectorOcmPort, error)

// VectorDeploymentReconciler reconciles a VectorDeployment object
type VectorDeploymentReconciler struct {
	client.Client
	Scheme                                    *runtime.Scheme
	Recorder                                  events.EventRecorder
	OcmAdapter                                VectorOcmPort
	PerProjectAdapter                         PerProjectAdapterFunc
	Metrics                                   *observability.Metrics
	jobs                                      *jobRegistry
	MaxArtifactManifestDownloadsPerDeployment int
	MaxGlobalArtifactManifestDownloads        int
	manifestPollInterval                      time.Duration
	manifestDownloadTimeout                   time.Duration
	manifestDownloadLimiter                   *artifactManifestDownloadLimiter
}

type resolvedVector struct {
	descriptorJSON []byte
	artifactRefs   []compref.Ref
	config         []byte
	configResolved bool
}

type artifactManifestDownloadLimiter struct {
	semaphore *semaphore.Weighted
}

func newArtifactManifestDownloadLimiter(limit int) *artifactManifestDownloadLimiter {
	return &artifactManifestDownloadLimiter{
		semaphore: semaphore.NewWeighted(int64(limit)),
	}
}

func (l *artifactManifestDownloadLimiter) acquire(ctx context.Context) (func(), error) {
	if err := l.semaphore.Acquire(ctx, 1); err != nil {
		return nil, fmt.Errorf("acquiring artifact manifest download slot failed: %w", err)
	}

	return func() { l.semaphore.Release(1) }, nil
}

// +kubebuilder:rbac:groups=konfidence.cloud,resources=vectordeployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=konfidence.cloud,resources=vectordeployments/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=konfidence.cloud,resources=vectordeployments/finalizers,verbs=update
// +kubebuilder:rbac:groups=konfidence.cloud,resources=artifactdeployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=konfidence.cloud,resources=vectordata,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups=konfidence.cloud,resources=vectordata/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=konfidence.cloud,resources=projects,verbs=get
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch

func (r *VectorDeploymentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) { //nolint:gocyclo
	log := logf.FromContext(ctx)
	log.Info("Reconciling VectorDeployment")

	vectorDeployment := &konfidence.VectorDeployment{}
	if err := r.Get(ctx, req.NamespacedName, vectorDeployment); err != nil {
		if apierrors.IsNotFound(err) && r.jobs != nil {
			if r.jobs.remove(req.NamespacedName) {
				r.Metrics.ObserveManifestInvalidation(observability.ManifestInvalidationDeleted)
			}
		}

		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	originalVectorDeployment := vectorDeployment.DeepCopy()
	patch := client.MergeFrom(originalVectorDeployment)

	vectorRef, err := compref.Parse(vectorDeployment.Spec.Vector)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to parse vector reference %s: %w", vectorDeployment.Spec.Vector, err)
	}

	adapter, err := r.adapterForReconcile(ctx, vectorDeployment)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("build OCM adapter: %w", err)
	}

	resolvedVector, err := r.resolveVector(ctx, vectorDeployment, *vectorRef, adapter)
	if err != nil {
		// The status patch further down is never reached on this path, so persist a stall here.
		if stallOnPermanentError(vectorDeployment, err) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w; %w", patchError, err)
			}

			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if len(resolvedVector.descriptorJSON) > 0 {
		vectorDeployment.Status.ResolvedVectorOcm = string(resolvedVector.descriptorJSON)
		meta.SetStatusCondition(
			&vectorDeployment.Status.Conditions,
			metav1.Condition{
				Type:               konfidence.VectorDownloadedCondition,
				Status:             metav1.ConditionTrue,
				Reason:             konfidence.VectorDownloadedCondition,
				Message:            fmt.Sprintf("Successfully downloaded vector %s from OCM repository", vectorDeployment.Spec.Vector),
				ObservedGeneration: vectorDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			},
		)
	}

	manifestResult, manifestRequeueAfter := r.resolveArtifactManifestsAsync(req.NamespacedName, vectorDeployment.Generation,
		vectorDeployment.UID, resolvedVector.artifactRefs, adapter)
	if manifestRequeueAfter > 0 {
		if !isReadyForCurrentGeneration(vectorDeployment) {
			setReadyConditionFalse(vectorDeployment, konfidence.VectorReadyReasonArtifactDeploymentsNotReady, "Waiting for download of artifactManifests")
		}

		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status while downloading artifactManifests: %w", patchError)
			}
		}

		log.Info("waiting for artifactManifest download job", "requeueAfter", manifestRequeueAfter)

		// Returning nil intentionally resets controller-runtime's queue backoff.
		// Manifest download backoff is tracked independently by jobRegistry, and
		// treating an in-flight job as an error would increase backoff for healthy work.
		return ctrl.Result{RequeueAfter: manifestRequeueAfter}, nil
	}

	if manifestResult.err != nil {
		permanent := stallOnPermanentError(vectorDeployment, manifestResult.err)
		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w; failed to download artifactManifests: %w",
					patchError, manifestResult.err)
			}
		}

		if permanent {
			// The immutable input cannot recover without a new job identity.
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, fmt.Errorf("failed to download artifactManifests for vectorDeployment %s: %w", vectorDeployment.Name, manifestResult.err)
	}

	allDeploymentsReady, err := r.handleArtifactDeployments(ctx, manifestResult.artifacts, vectorDeployment, log)
	if err == nil && !allDeploymentsReady {
		setReadyConditionFalse(vectorDeployment, konfidence.VectorReadyReasonArtifactDeploymentsNotReady, "Waiting for the ArtifactDeployments to be ready")
	}

	if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
		if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
			patchErrorMessage := "unable to update vectorDeployment status"

			if err != nil && !errors.Is(err, errArtifactDeploymentCollision) {
				reconcileError := fmt.Errorf("failed to handle artifact deployments for vector deployment %s : %w", vectorDeployment.Name, err)
				return ctrl.Result{}, fmt.Errorf("%s: %w; %w", patchErrorMessage, patchError, reconcileError)
			}

			return ctrl.Result{}, fmt.Errorf("%s: %w", patchErrorMessage, patchError)
		}
	}
	if err != nil {
		// A name collision is not a failure: the bumped salt was just persisted above, so requeue cleanly
		// (no error backoff) to deploy under the re-salted name on the next reconcile.
		if errors.Is(err, errArtifactDeploymentCollision) {
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		return ctrl.Result{}, fmt.Errorf("failed to handle artifact deployments for vector deployment %s: %w", vectorDeployment.Name, err)
	}
	if !allDeploymentsReady {
		log.Info("waiting for artifact deployments to be ready")
		return ctrl.Result{}, nil
	}

	// Create (or re-use) the VectorData CR carrying the resolved authored configuration and aggregated
	// DeploymentResults. This step is a singleton action per vector.
	// The runtime-specific implementor (e.g. the in-tree Kubernetes adapter in `internal/vectordata`)
	// watches VectorData and materializes it on the target runtime (e.g. as a ConfigMap).
	resolvedVector, err = r.ensureVectorDataConfigResolved(ctx, vectorDeployment, *vectorRef, resolvedVector, adapter)
	if err != nil {
		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w; %w", patchError, err)
			}
		}
		return ctrl.Result{}, fmt.Errorf("resolve vector config for vector deployment %s: %w", vectorDeployment.Name, err)
	}
	if err := r.handleVectorData(ctx, vectorDeployment, resolvedVector.config, log); err != nil {
		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w; %w", patchError, err)
			}
		}
		return ctrl.Result{}, fmt.Errorf("failed to create VectorData for vector deployment %s: %w", vectorDeployment.Name, err)
	}

	// Gate VectorReady on the runtime-specific implementor having reported VectorData.Ready=True. If it is still
	// pending (CR just created, implementor hasn't observed it yet, or the implementor is reporting a transient
	// error), set VectorReady=False and rely on the controller's Owns(&VectorData{}) watch to retrigger
	// reconciliation when the implementor updates the VectorData status.
	vectorDataReady, vdErr := r.vectorDataIsReady(ctx, vectorDeployment)
	if vdErr != nil {
		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w; %w", patchError, vdErr)
			}
		}
		return ctrl.Result{}, fmt.Errorf("failed to read VectorData readiness for vector deployment %s: %w", vectorDeployment.Name, vdErr)
	}
	if !vectorDataReady {
		log.Info("waiting for VectorData to be materialized by the runtime implementor")
		setReadyConditionFalse(vectorDeployment, konfidence.VectorReadyReasonVectorDataNotReady, "Waiting for the VectorData to be materialized")
		if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
			if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
				return ctrl.Result{}, fmt.Errorf("unable to update vectorDeployment status: %w", patchError)
			}
		}
		return ctrl.Result{}, nil
	}

	// set status condition VectorReadyCondition to True
	meta.SetStatusCondition(&vectorDeployment.Status.Conditions, metav1.Condition{
		Type:               konfidence.VectorReadyCondition,
		Status:             metav1.ConditionTrue,
		Reason:             konfidence.VectorReadyCondition,
		Message:            fmt.Sprintf("Vector deployment %s is ready", vectorDeployment.Name),
		ObservedGeneration: vectorDeployment.Generation,
		LastTransitionTime: metav1.Now(),
	})

	if !reflect.DeepEqual(vectorDeployment.Status, originalVectorDeployment.Status) {
		if patchError := r.Client.Status().Patch(ctx, vectorDeployment, patch); patchError != nil {
			return ctrl.Result{}, fmt.Errorf("failed to update vectorDeployment status: %w", patchError)
		}
	}

	log.Info("VectorDeployment reconciled successfully")
	return ctrl.Result{}, nil
}

func (r *VectorDeploymentReconciler) handleArtifactDeployments(
	ctx context.Context,
	artifacts []resolvedArtifactManifest,
	vectorDeployment *konfidence.VectorDeployment,
	log logr.Logger,
) (bool, error) {
	// Build fresh maps from scratch so removed artifacts are no longer referenced.
	// We use nil initially and allocate lazily to avoid spurious status patches when
	// DeepEqual compares nil (server value after omitempty round-trip) vs. empty map.
	var (
		resultingArtifactDeployments = make(map[string]konfidence.LocalArtifactDeploymentReference, len(artifacts))
		deploymentResults            = make(map[string]konfidence.ComponentDeploymentResults)
		artifactTypes                = make(konfidence.ArtifactTypeSet)
		artifactDeployments          []*konfidence.ArtifactDeployment
	)
	allReady := true

	ns := &corev1.Namespace{}
	if err := r.Get(ctx, types.NamespacedName{Name: vectorDeployment.Namespace}, ns); err != nil {
		return false, fmt.Errorf("failed to get namespace %q: %w", vectorDeployment.Namespace, err)
	}
	landscapeName := ns.Labels[pkgctrl.LandscapeNameLabel]

	for _, artifact := range artifacts {
		artifactRef := artifact.Reference
		artifactManifest := artifact.Manifest
		reusePolicy := artifactReusePolicy(artifactManifest.AllowReuse)
		created := false

		var uid *string
		if !artifactManifest.AllowReuse {
			uid = new(string(vectorDeployment.UID))
		}

		// Read the persisted collision salt for this artifact (keyed by component). The loop builds a fresh
		// local map and only writes it back after the range, so this reads last reconcile's value. nil -> 0.
		prev := vectorDeployment.Status.ResultingArtifactDeployments[artifactRef.Component]
		var collisionCount int32
		if prev.CollisionCount != nil {
			collisionCount = *prev.CollisionCount
		}

		deploymentName, deploymentHash, err := ConstructArtifactDeploymentName(artifactRef.Component, artifactRef.Version, uid, collisionCount)
		if err != nil {
			r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultError)
			return false, fmt.Errorf("failed to construct artifact deployment name for %q: %w", artifactRef.String(), err)
		}

		// fetch existing artifact deployment from k8s api
		artifactDeployment := &konfidence.ArtifactDeployment{}
		err = r.Get(ctx, types.NamespacedName{Namespace: vectorDeployment.Namespace, Name: deploymentName}, artifactDeployment)
		if err != nil {
			// if error is not NotFound then return error
			if !apierrors.IsNotFound(err) {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultError)
				return false, fmt.Errorf("failed to get artifact deployment %q: %w", deploymentName, err)
			}

			log.Info("ArtifactDeployment not found, create new one", "name", deploymentName)
			artifactDeployment = r.constructArtifactDeployment(artifactRef, artifactManifest, vectorDeployment, deploymentName,
				deploymentHash, uid, landscapeName)
			if err := r.Create(ctx, artifactDeployment); err != nil {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultError)
				return false, fmt.Errorf("failed to create ArtifactDeployment resource %s: %w", deploymentName, err)
			}

			created = true
			r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultCreated)
			msg := fmt.Sprintf("Created ArtifactDeployment %s for VectorDeployment %s", deploymentName, vectorDeployment.Name)
			r.Recorder.Eventf(vectorDeployment, nil, corev1.EventTypeNormal, "ArtifactDeploymentCreated", "ArtifactDeploymentCreated", msg)
			log.Info(msg)
		} else {
			// A deterministic name collision: the AD found under this name belongs to a different artifact.
			// Recover the K8s Deployment way -- bump the per-artifact collisionCount salt, persist it, and
			// requeue so the next reconcile computes a fresh (re-salted) name. Not a hard failure.
			gotComponent := artifactDeployment.Annotations[pkgctrl.ArtifactComponentAnnotation]
			gotVersion := artifactDeployment.Annotations[pkgctrl.ArtifactVersionAnnotation]
			if gotComponent != artifactRef.Component || gotVersion != artifactRef.Version {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultCollision)
				msg := fmt.Sprintf(
					"ArtifactDeployment name %q collides: expected component %q version %q but found component %q version %q",
					deploymentName, artifactRef.Component, artifactRef.Version, gotComponent, gotVersion)
				r.Recorder.Eventf(vectorDeployment, nil, corev1.EventTypeWarning,
					"ArtifactDeploymentHashCollision", "ArtifactDeploymentHashCollision", msg)

				// Guard against an unbounded bump loop: this many consecutive salts still colliding is a bug,
				// not bad luck in a large hash space, so fail loudly instead of requeueing forever.
				if collisionCount >= 5 {
					log.Error(nil, msg, "name", deploymentName, "collisionCount", collisionCount)
					setStalledConditionTrue(vectorDeployment, konfidence.VectorDeploymentStalledReasonArtifactDeploymentNamingCollision,
						fmt.Sprintf("%s (giving up after %d salts)", msg, collisionCount))
					return false, fmt.Errorf("%s (giving up after %d salts)", msg, collisionCount)
				}

				collisionCount++
				log.Info("ArtifactDeployment name collision, bumping salt and requeueing",
					"name", deploymentName, "component", artifactRef.Component, "collisionCount", collisionCount)
				// Persist only the bumped salt for this component and requeue. We write straight to status
				// (rather than the loop-local map) because we return before the post-range write-back runs.
				// Preserve any existing entries; the next reconcile rebuilds the full map from scratch.
				if vectorDeployment.Status.ResultingArtifactDeployments == nil {
					vectorDeployment.Status.ResultingArtifactDeployments = map[string]konfidence.LocalArtifactDeploymentReference{}
				}
				vectorDeployment.Status.ResultingArtifactDeployments[artifactRef.Component] = konfidence.LocalArtifactDeploymentReference{
					Name:           prev.Name,
					CollisionCount: &collisionCount,
				}
				return false, errArtifactDeploymentCollision
			}
			log.Info("ArtifactDeployment found, update existing one", "name", deploymentName)
		}

		labelsChanged := false
		if artifactDeployment.Labels == nil {
			artifactDeployment.Labels = make(map[string]string)
		}

		if artifactDeployment.Labels[pkgctrl.LandscapeNameLabel] != landscapeName {
			artifactDeployment.Labels[pkgctrl.LandscapeNameLabel] = landscapeName
			labelsChanged = true
		}

		var ownerRef *metav1.OwnerReference = nil
		for _, ref := range artifactDeployment.OwnerReferences {
			if ref.UID == vectorDeployment.UID {
				ownerRef = &ref
				break
			}
		}

		ownerWasMissing := ownerRef == nil
		if ownerRef == nil {
			log.Info("Adding owner reference to existing artifact deployment", "vector", vectorDeployment.Spec.Vector, "name", artifactDeployment.Name)
			if err := controllerutil.SetOwnerReference(vectorDeployment, artifactDeployment, r.Scheme); err != nil {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultError)
				return false, fmt.Errorf("unable to add vectorDeployment owner reference to artifactDeployment: %w", err)
			}

		} else {
			log.Info("ArtifactDeployment already has owner reference", "vector", vectorDeployment.Spec.Vector, "name", artifactDeployment.Name)
		}
		if ownerWasMissing || labelsChanged {
			if err := r.Update(ctx, artifactDeployment); err != nil {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultError)
				return false, fmt.Errorf("failed to update metadata for ArtifactDeployment %q: %w", artifactDeployment.Name, err)
			}

			if !created && ownerWasMissing {
				r.Metrics.ObserveArtifactDeployment(reusePolicy, observability.ArtifactDeploymentResultReused)
			}

			r.Recorder.Eventf(vectorDeployment, nil, corev1.EventTypeNormal,
				"ArtifactDeploymentUpdated", "ArtifactDeploymentUpdated",
				fmt.Sprintf("Updated metadata for ArtifactDeployment %s", artifactDeployment.Name))
		}

		// Update the artifact deployment to the status map of the VectorDeployment. Carry the collision salt
		// forward: once bumped it is permanent for this artifact slot, otherwise the next reconcile would
		// recompute the unsalted (colliding) name and orphan this deployment.
		resultingArtifactDeployments[artifactRef.Component] = konfidence.LocalArtifactDeploymentReference{
			Name:           artifactDeployment.Name,
			ArtifactType:   artifactManifest.Type,
			CollisionCount: prev.CollisionCount,
		}
		artifactTypes[artifactDeployment.Spec.ArtifactType] = struct{}{}

		// The deployer may publish provisional results before readiness (deployer spec section 4).
		// Copy the reported results independently of lifecycle conditions. VectorData creation is
		// gated separately on all ArtifactDeployments being ready.
		if len(artifactDeployment.Status.DeploymentResults) > 0 {
			deploymentResults[artifactRef.Component] = artifactDeployment.Status.DeploymentResults
		}
		if !meta.IsStatusConditionTrue(artifactDeployment.Status.Conditions, konfidence.ArtifactDeploymentReadyCondition) {
			allReady = false
		}

		artifactDeployments = append(artifactDeployments, artifactDeployment)
	}

	// Write local maps back to status. Assign nil when empty so that the
	// omitempty JSON tag round-trips cleanly and reflect.DeepEqual stays stable.
	if len(resultingArtifactDeployments) > 0 {
		vectorDeployment.Status.ResultingArtifactDeployments = resultingArtifactDeployments
	} else {
		vectorDeployment.Status.ResultingArtifactDeployments = nil
	}
	if len(deploymentResults) > 0 {
		vectorDeployment.Status.DeploymentResults = deploymentResults
	} else {
		vectorDeployment.Status.DeploymentResults = nil
	}
	vectorDeployment.Status.ArtifactTypes = slices.Sorted(maps.Keys(artifactTypes))

	// set status condition ArtifactDeploymentsCreatedCondition to created
	meta.SetStatusCondition(&vectorDeployment.Status.Conditions, metav1.Condition{
		Type:               konfidence.ArtifactDeploymentsCreatedCondition,
		Status:             metav1.ConditionTrue,
		Reason:             konfidence.ArtifactDeploymentsCreatedCondition,
		Message:            fmt.Sprintf("Successfully created Artifact deployments for vector deployment %s", vectorDeployment.Name),
		ObservedGeneration: vectorDeployment.Generation,
		LastTransitionTime: metav1.Now(),
	})

	reconcileStalledStatusWithDeployments(vectorDeployment, artifactDeployments)

	if allReady {
		meta.SetStatusCondition(&vectorDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.VectorDeployedCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.VectorDeployedCondition,
			Message:            fmt.Sprintf("All artifacts of vector deployment %s are deployed", vectorDeployment.Name),
			ObservedGeneration: vectorDeployment.Generation,
			LastTransitionTime: metav1.Now(),
		})
	}

	return allReady, nil
}

func mapTaskManifestsToLandscape(taskManifests []TaskManifest) []konfidence.TaskManifest {
	landscapeTaskManifests := make([]konfidence.TaskManifest, len(taskManifests))
	for i, taskManifest := range taskManifests {
		landscapeTaskManifests[i] = konfidence.TaskManifest{
			Name:      taskManifest.Name,
			Type:      taskManifest.Type,
			DependsOn: taskManifest.DependsOn,
			Spec:      runtime.RawExtension{Raw: []byte(taskManifest.Spec)},
		}
	}
	return landscapeTaskManifests
}

func mapArtifactResourcesToLandscape(resources []OCMResource) []konfidence.OCMResource {
	landscapeResources := make([]konfidence.OCMResource, 0, len(resources))
	for _, resource := range resources {
		labels := make([]konfidence.OCMResourceLabel, len(resource.Labels))
		for i, l := range resource.Labels {
			labels[i] = konfidence.OCMResourceLabel{
				Name:    l.Name,
				Value:   runtime.RawExtension{Raw: l.Value},
				Signing: l.Signing,
				Version: l.Version,
			}
		}
		var digest *konfidence.OCMResourceDigest
		if resource.Digest != nil {
			digest = &konfidence.OCMResourceDigest{
				HashAlgorithm:          resource.Digest.HashAlgorithm,
				NormalisationAlgorithm: resource.Digest.NormalisationAlgorithm,
				Value:                  resource.Digest.Value,
			}
		}
		landscapeResources = append(landscapeResources, konfidence.OCMResource{
			Name:    resource.Name,
			Content: runtime.RawExtension{Raw: resource.Content},
			Type:    resource.Type,
			Labels:  labels,
			Digest:  digest,
		})
	}
	return landscapeResources
}

// SetupWithManager sets up the controller with the Manager.
func (r *VectorDeploymentReconciler) SetupWithManager(mgr ctrl.Manager, controllerName string, excludedNamespaces pkgctrl.NamespaceExclusions) error {
	if r.manifestPollInterval < 1 {
		r.manifestPollInterval = defaultArtifactManifestPollInterval
	}

	if r.MaxArtifactManifestDownloadsPerDeployment == 0 {
		r.MaxArtifactManifestDownloadsPerDeployment = DefaultArtifactManifestDownloadsPerVectorDeployment
	} else if r.MaxArtifactManifestDownloadsPerDeployment < 1 || r.MaxArtifactManifestDownloadsPerDeployment > MaxParallelArtifactManifestDownloads {
		return fmt.Errorf("maximum artifact manifest downloads per deployment must be between 1 and %d, got %d",
			MaxParallelArtifactManifestDownloads, r.MaxArtifactManifestDownloadsPerDeployment,
		)
	}

	if r.MaxGlobalArtifactManifestDownloads == 0 {
		r.MaxGlobalArtifactManifestDownloads = DefaultGlobalArtifactManifestDownloads
	} else if r.MaxGlobalArtifactManifestDownloads < 1 || r.MaxGlobalArtifactManifestDownloads > MaxParallelArtifactManifestDownloads {
		return fmt.Errorf("maximum global artifact manifest downloads must be between 1 and %d, got %d", MaxParallelArtifactManifestDownloads,
			r.MaxGlobalArtifactManifestDownloads)
	}

	if r.manifestDownloadLimiter == nil {
		r.manifestDownloadLimiter = newArtifactManifestDownloadLimiter(r.MaxGlobalArtifactManifestDownloads)
	}

	if r.manifestDownloadTimeout <= 0 {
		r.manifestDownloadTimeout = defaultArtifactManifestDownloadTimeout
	}
	if r.jobs == nil {
		r.jobs = newJobRegistry(r.Metrics)
	}

	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		<-ctx.Done()
		r.jobs.shutdown()
		return nil
	})); err != nil {
		return fmt.Errorf("register artifact manifest job shutdown hook: %w", err)
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&konfidence.VectorDeployment{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&konfidence.ArtifactDeployment{}, builder.MatchEveryOwner).
		// Re-reconcile the parent VectorDeployment when the runtime-specific implementor flips
		// VectorData.Status.Ready, so the lifecycle can progress to VectorReady without polling.
		Owns(&konfidence.VectorData{}).
		Named(controllerName).
		Complete(excludedNamespaces.Wrap(r))
}

func (r *VectorDeploymentReconciler) constructArtifactDeployment(
	ref compref.Ref,
	artifactManifest ArtifactManifest,
	vectorDeployment *konfidence.VectorDeployment,
	deploymentName string,
	deploymentHash string,
	uid *string,
	landscapeName string,
) *konfidence.ArtifactDeployment {
	// map task manifests from domain.TaskManifest to konfidence.TaskManifest
	taskManifests := mapTaskManifestsToLandscape(artifactManifest.Tasks)
	artifactResources := mapArtifactResourcesToLandscape(artifactManifest.Resources)

	ann := map[string]string{
		pkgctrl.ArtifactComponentAnnotation: ref.Component,
		pkgctrl.ArtifactVersionAnnotation:   ref.Version,
		pkgctrl.ArtifactHashAnnotation:      deploymentHash,
		pkgctrl.AllowReuseAnnotation:        fmt.Sprintf("%t", artifactManifest.AllowReuse),
	}
	if uid != nil {
		ann[pkgctrl.VectorDeploymentUIDAnnotation] = *uid
	}
	labels := map[string]string{
		pkgctrl.LandscapeNameLabel: landscapeName,
	}

	return &konfidence.ArtifactDeployment{
		Name:        deploymentName,
		Namespace:   vectorDeployment.Namespace,
		Annotations: ann,
		Labels:      labels,
		Spec: konfidence.ArtifactDeploymentSpec{
			ArtifactType:  artifactManifest.Type,
			TaskManifests: taskManifests,
			Component: konfidence.OCMComponent{
				Name:       ref.Component,
				Version:    ref.Version,
				Repository: runtime.RawExtension{Raw: artifactManifest.Repository},
				Resources:  artifactResources,
			},
		},
	}
}

// resolveVector returns the vector data needed by the reconcile flow. Artifact references can be reconstructed from
// the cached descriptor status, but the config blob is only available when the descriptor is fetched from OCM.
func (r *VectorDeploymentReconciler) resolveVector(
	ctx context.Context,
	vd *konfidence.VectorDeployment,
	vectorRef compref.Ref,
	adapter VectorOcmPort,
) (resolvedVector, error) {
	var resolved resolvedVector

	if vd.Status.ResolvedVectorOcm == "" {
		descr, err := adapter.GetVectorDescriptor(ctx, vectorRef)
		if err != nil {
			return resolvedVector{}, fmt.Errorf("failed to fetch vector OCM for vector deployment %s: %w", vd.Name, err)
		}

		resolved = resolvedVector{
			descriptorJSON: descr.DescriptorJSON,
			artifactRefs:   descr.References,
			config:         descr.Configuration,
			configResolved: true,
		}
	} else {
		artifactRefs, err := artifactRefsFromStatus(vd.Status.ResolvedVectorOcm, vectorRef)
		if err != nil {
			return resolvedVector{}, fmt.Errorf("failed to parse artifact refs from status for vector deployment %s: %w", vd.Name, err)
		}

		resolved = resolvedVector{artifactRefs: artifactRefs}
	}

	if err := validateArtifactReferences(resolved.artifactRefs); err != nil {
		return resolvedVector{}, err
	}

	return resolved, nil
}

func validateArtifactReferences(refs []compref.Ref) error {
	duplicates := collection.FindDuplicatesBy(refs, func(ref compref.Ref) string { return ref.Component })
	if len(duplicates) == 0 {
		return nil
	}

	duplicate := duplicates[0]
	return &PermanentError{
		Reason: konfidence.VectorDeploymentStalledReasonDuplicateArtifact,
		Err: fmt.Errorf("vector contains artifact %q more than once with versions %q and %q",
			duplicate.Duplicate.Component,
			duplicate.First.Version,
			duplicate.Duplicate.Version,
		),
	}
}

func (r *VectorDeploymentReconciler) ensureVectorDataConfigResolved(
	ctx context.Context,
	vd *konfidence.VectorDeployment,
	vectorRef compref.Ref,
	resolved resolvedVector,
	adapter VectorOcmPort,
) (resolvedVector, error) {
	if resolved.configResolved {
		return resolved, nil
	}
	// Cheap kube-apiserver read to avoid the more expensive OCM refetch: if the VectorData CR already exists,
	// handleVectorData only observes it and never needs the config blob, so skip resolution entirely.
	if err := r.Get(ctx, types.NamespacedName{Name: vd.Name, Namespace: vd.Namespace}, &konfidence.VectorData{}); err == nil {
		resolved.configResolved = true
		return resolved, nil
	} else if !apierrors.IsNotFound(err) {
		return resolvedVector{}, fmt.Errorf("get VectorData %s/%s: %w", vd.Namespace, vd.Name, err)
	}
	descr, err := adapter.GetVectorDescriptor(ctx, vectorRef)
	if err != nil {
		return resolvedVector{}, fmt.Errorf("refetch OCM config blob: %w", err)
	}
	resolved.config = descr.Configuration
	resolved.configResolved = true
	return resolved, nil
}

// resolveArtifactManifestsAsync returns a positive requeue duration while a
// background job is running or while a failed job is in retry backoff.
func (r *VectorDeploymentReconciler) resolveArtifactManifestsAsync(nn types.NamespacedName, generation int64,
	uid types.UID, artifactReferences []compref.Ref, adapter VectorOcmPort) (artifactManifestResult, time.Duration) {
	if len(artifactReferences) == 0 {
		// Remove any registered job and retry state so an obsolete result cannot be applied later.
		if r.jobs.remove(nn) {
			r.Metrics.ObserveManifestInvalidation(observability.ManifestInvalidationEmptyReferences)
		}
		return artifactManifestResult{}, 0
	}

	references := sortedArtifactReferences(artifactReferences)
	referenceKeys := artifactReferenceKeys(references)

	if job, exists := r.jobs.get(nn); exists {
		if job.matches(generation, uid, referenceKeys) {
			result, completed := r.jobs.completedResult(nn, job)
			if !completed {
				return artifactManifestResult{}, r.manifestPollInterval
			}

			return result, 0
		}

		// Generation, UID, or references changed. Discard any running job,
		// successful cached result, and retry state belonging to the old identity.
		logf.Log.WithName(VectorDeploymentControllerName).Info("discarding artifact manifest job with stale identity",
			"jobKey", nn.String(), "existingGeneration", job.generation, "requestedGeneration", generation,
			"existingUID", string(job.uid), "requestedUID", string(uid),
		)

		reason := job.invalidationReason(generation, uid, referenceKeys)
		if r.jobs.remove(nn) {
			r.Metrics.ObserveManifestInvalidation(reason)
		}
	}

	// Do not capture storage owned by the current reconciliation after it returns.
	// The adapter is passed by value so each job holds its own project-scoped reference,
	// preventing concurrent reconciles from racing on a shared r.OcmAdapter field.
	launched, retryAfter := r.jobs.launch(nn, generation, uid, referenceKeys, func(ctx context.Context) artifactManifestResult {
		return r.downloadArtifactManifests(ctx, references, adapter)
	})

	if retryAfter > 0 {
		return artifactManifestResult{}, retryAfter
	}
	if !launched {
		return artifactManifestResult{err: context.Canceled}, 0
	}

	return artifactManifestResult{}, r.manifestPollInterval
}

func (r *VectorDeploymentReconciler) downloadArtifactManifests(
	ctx context.Context, artifactReferences []compref.Ref, adapter VectorOcmPort,
) artifactManifestResult {
	if len(artifactReferences) == 0 {
		return artifactManifestResult{}
	}

	artifacts := make([]resolvedArtifactManifest, len(artifactReferences))
	pool, poolCtx := errgroup.WithContext(ctx)
	pool.SetLimit(min(r.MaxArtifactManifestDownloadsPerDeployment, len(artifactReferences)))

	var permanentErr error
	var permanentErrOnce sync.Once

	for i, artifactRef := range artifactReferences {
		pool.Go(func() (err error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					err = fmt.Errorf("panic while downloading artifact manifest for %q: %v", artifactRef.String(), recovered)
				}

				if _, ok := errors.AsType[*PermanentError](err); ok {
					permanentErrOnce.Do(func() {
						permanentErr = err
					})
				}
			}()

			release, err := r.manifestDownloadLimiter.acquire(poolCtx)
			if err != nil {
				return fmt.Errorf("waiting to download artifact manifest for %q: %w", artifactRef.String(), err)
			}
			defer release()

			r.Metrics.IncManifestDownloadsActive()
			defer r.Metrics.DecManifestDownloadsActive()

			downloadCtx, cancel := context.WithTimeout(poolCtx, r.manifestDownloadTimeout)
			defer cancel()

			manifest, err := adapter.GetArtifactManifestByReference(downloadCtx, artifactRef)
			if err != nil {
				return fmt.Errorf("failed to fetch artifact component version for %q: %w", artifactRef.String(), err)
			}

			artifacts[i] = resolvedArtifactManifest{
				Reference: artifactRef,
				Manifest:  manifest,
			}
			return nil
		})
	}

	waitErr := pool.Wait()
	if permanentErr != nil {
		return artifactManifestResult{err: permanentErr}
	}
	if waitErr != nil {
		return artifactManifestResult{err: waitErr}
	}

	return artifactManifestResult{artifacts: artifacts}
}

func isReadyForCurrentGeneration(vectorDeployment *konfidence.VectorDeployment) bool {
	condition := meta.FindStatusCondition(vectorDeployment.Status.Conditions, konfidence.VectorReadyCondition)
	return condition != nil &&
		condition.Status == metav1.ConditionTrue &&
		condition.ObservedGeneration == vectorDeployment.Generation
}

func sortedArtifactReferences(references []compref.Ref) []compref.Ref {
	sorted := append([]compref.Ref(nil), references...)
	slices.SortFunc(sorted, func(a, b compref.Ref) int {
		return cmp.Compare(a.String(), b.String())
	})
	return sorted
}

func artifactReferenceKeys(references []compref.Ref) []string {
	keys := make([]string, len(references))
	for i := range references {
		keys[i] = references[i].String()
	}
	return keys
}

func artifactReusePolicy(allowReuse bool) string {
	if allowReuse {
		return observability.ReusePolicyEnabled
	}
	return observability.ReusePolicyDisabled
}

// adapterForReconcile returns the VectorOcmPort to use for the current reconcile.
// When PerProjectAdapter is set it builds a fresh adapter from the owning Project's
// OCMCryptoConfig — isolating credentials per project and picking up rotations without
// a restart. When PerProjectAdapter is nil (unit tests) it returns r.OcmAdapter directly.
// The returned adapter must NOT be stored back on r — callers pass it through as a local
// to avoid racing with background goroutines that hold adapters from earlier reconciles.
func (r *VectorDeploymentReconciler) adapterForReconcile(ctx context.Context, vd *konfidence.VectorDeployment) (VectorOcmPort, error) {
	if r.PerProjectAdapter == nil {
		if r.OcmAdapter == nil {
			return nil, fmt.Errorf("VectorDeploymentReconciler requires either PerProjectAdapter or OcmAdapter to be set")
		}
		return r.OcmAdapter, nil
	}

	ns := &corev1.Namespace{}
	if err := r.Get(ctx, types.NamespacedName{Name: vd.Namespace}, ns); err != nil {
		return nil, fmt.Errorf("get namespace %q: %w", vd.Namespace, err)
	}

	projectName := ns.Labels[pkgctrl.ProjectNameLabel]
	if projectName == "" {
		return nil, fmt.Errorf("namespace %q is missing label %s", vd.Namespace, pkgctrl.ProjectNameLabel)
	}

	project := &konfidence.Project{}
	if err := r.Get(ctx, types.NamespacedName{Name: projectName}, project); err != nil {
		return nil, fmt.Errorf("get project %q: %w", projectName, err)
	}

	projectNamespace := project.Status.Namespace
	if projectNamespace == "" {
		return nil, fmt.Errorf("project %q has no namespace configured", projectName)
	}

	adapter, err := r.PerProjectAdapter(ctx, projectName, projectNamespace, project.Spec.OCMCryptoConfig)
	if err != nil {
		return nil, fmt.Errorf("build OCM adapter for project %q: %w", projectName, err)
	}
	return adapter, nil
}
