package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	VectorDataKind = "VectorData"

	// VectorDataReadyCondition is set to True by core once all expected deployers have
	// reported readiness in DeployerReports. It must not be written directly by deployers.
	VectorDataReadyCondition = "Ready"

	// VectorDataReasonMaterialized is the canonical Reason on VectorDataReadyCondition=True.
	VectorDataReasonMaterialized = "Materialized"

	// VectorDataReasonDeployersPending is set when one or more expected deployers have not
	// yet reported readiness.
	VectorDataReasonDeployersPending = "DeployersPending"

	// VectorDataReasonDeployerFailed is set when at least one deployer has reported a
	// non-retryable failure.
	VectorDataReasonDeployerFailed = "DeployerFailed"

	// DeployerReasonFailed is the canonical Reason value a deployer must set on its
	// DeployerReadinessStatus to signal a non-retryable failure. Core treats any entry
	// with Ready=false and this Reason as terminal; all other non-ready entries are
	// treated as still pending.
	DeployerReasonFailed = "Failed"
)

// VectorDataSpec is the LCP→landscape-orchestrator contract for vector-scoped data.
// The vector deployment controller resolves the OCM envelope `{features, authored}`, aggregates per-AD
// DeploymentResults, and records the set of deployers expected to contribute readiness.
// Each deployer reports its own readiness via DeployerReports on the status subresource.
// Core aggregates those reports and sets the Ready condition once all expected deployers have reported.
type VectorDataSpec struct {
	// Features carries the optional "features" subset of the OCM envelope, verbatim JSON.
	// +optional
	Features *runtime.RawExtension `json:"features,omitempty"`

	// Authored carries the optional "authored" subset of the OCM envelope, verbatim JSON.
	// +optional
	Authored *runtime.RawExtension `json:"authored,omitempty"`

	// DeploymentResults aggregated from underlying ArtifactDeployments, keyed by artifact
	// component name; the value lists every result emitted by that component. Within a
	// component's list, results are unique by (name, type).
	// +optional
	// +kubebuilder:validation:MaxProperties=64
	// +kubebuilder:validation:XValidation:rule="self.all(k,self[k].all(a,self[k].exists_one(b,b.name==a.name&&b.type==a.type)))"
	DeploymentResults map[string]ComponentDeploymentResults `json:"deploymentResults,omitempty"`

	// ExpectedDeployers lists the ArtifactTypes whose deployers are expected to contribute a
	// readiness report on this VectorData. Set by core at creation time from the distinct
	// ArtifactTypes present in the vector's ArtifactDeployments. Immutable once set.
	// +optional
	// +kubebuilder:validation:MaxItems=32
	ExpectedDeployers []ArtifactType `json:"expectedDeployers,omitempty"`
}

// ComponentDeploymentResults lists the deployment results emitted by a single component.
// +kubebuilder:validation:MaxItems=16
type ComponentDeploymentResults []DeploymentResult

// DeployerReadinessStatus is a deployer's self-reported readiness for a VectorData instance.
// Deployers write their own entry in VectorData.Status.DeployerReports keyed by their ArtifactType.
// Core reads all entries, compares against Spec.ExpectedDeployers, and sets the Ready condition.
type DeployerReadinessStatus struct {
	// Ready is true when the deployer has successfully completed its VectorData-related work.
	Ready bool `json:"ready"`

	// Reason is a CamelCase word summarising why Ready is in its current state.
	// +optional
	Reason string `json:"reason,omitempty"`

	// Message is a human-readable description of the current state.
	// +optional
	Message string `json:"message,omitempty"`

	// LastTransitionTime is when Ready last changed.
	LastTransitionTime metav1.Time `json:"lastTransitionTime"`
}

type VectorDataStatus struct {
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// DeployerReports holds each deployer's self-reported readiness, keyed by ArtifactType.
	// Deployers patch only their own key. Core reads this map to compute the aggregate Ready condition.
	// +optional
	// +kubebuilder:validation:MaxProperties=32
	DeployerReports map[string]DeployerReadinessStatus `json:"deployerReports,omitempty"`
}

// VectorData is the schema for the vectordata API.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:categories=konfidence;kden
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.spec) || has(self.spec)", message="Spec is required once set"
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=".status.conditions[?(@.type==\"Ready\")].status"
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=".status.conditions[?(@.type==\"Ready\")].reason"
//
//nolint:lll // Kubebuilder annotations are intentionally long.
type VectorData struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +kubebuilder:validation:Optional
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="VectorData spec is immutable after it has been set"
	Spec   VectorDataSpec   `json:"spec,omitempty"`
	Status VectorDataStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

type VectorDataList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VectorData `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VectorData{}, &VectorDataList{})
}
