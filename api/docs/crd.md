---
title: CRD
description: Custom Resource Definition specifications for Konfidence Kubernetes resources.
outline: [2, 3]
editLink: true
lastUpdated: true
---

# API Reference

## Packages
- [konfidence.cloud/v1alpha1](#konfidencecloudv1alpha1)


## konfidence.cloud/v1alpha1

Package v1alpha1 contains API Schema definitions for the konfidence v1alpha1 API group.

### Resource Types
- [ActivationTaskExecution](#activationtaskexecution)
- [ActivationTaskRegistration](#activationtaskregistration)
- [ArtifactDeployment](#artifactdeployment)
- [DeploymentTarget](#deploymenttarget)
- [Landscape](#landscape)
- [Project](#project)
- [Stage](#stage)
- [StageVersion](#stageversion)
- [StageVersionUsage](#stageversionusage)
- [TaskExecution](#taskexecution)
- [VectorActivation](#vectoractivation)
- [VectorData](#vectordata)
- [VectorDeployment](#vectordeployment)
- [VectorMigration](#vectormigration)
- [VectorPromotion](#vectorpromotion)
- [VectorPromotionConfig](#vectorpromotionconfig)
- [VectorTemplate](#vectortemplate)



#### ActivationTaskExecution



ActivationTaskExecution is the Schema for the ActivationTaskExecutions API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ActivationTaskExecution` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[ActivationTaskExecutionSpec](#activationtaskexecutionspec)_ | spec defines the desired state of ActivationTaskExecution |  | Required: \{\} <br /> |
| `status` _[ActivationTaskExecutionStatus](#activationtaskexecutionstatus)_ | status defines the observed state of ActivationTaskExecution |  | Optional: \{\} <br /> |


#### ActivationTaskExecutionList



ActivationTaskExecutionList contains a list of ActivationTaskExecution





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ActivationTaskExecutionList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[ActivationTaskExecution](#activationtaskexecution) array_ |  |  |  |


#### ActivationTaskExecutionSpec



ActivationTaskExecutionSpec defines the desired state of ActivationTaskExecution



_Appears in:_
- [ActivationTaskExecution](#activationtaskexecution)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `type` _string_ |  |  |  |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ |  |  |  |
| `vectorActivation` _string_ | VectorActivation is a temporary field that contains the name of the associated vectorActivation |  |  |


#### ActivationTaskExecutionStatus



ActivationTaskExecutionStatus defines the observed state of ActivationTaskExecution.



_Appears in:_
- [ActivationTaskExecution](#activationtaskexecution)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |


#### ActivationTaskRegistration



ActivationTaskRegistration is the Schema for the activationtaskregistrations API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ActivationTaskRegistration` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[ActivationTaskRegistrationSpec](#activationtaskregistrationspec)_ | spec defines the desired state of ActivationTaskRegistration |  | Required: \{\} <br /> |
| `status` _[ActivationTaskRegistrationStatus](#activationtaskregistrationstatus)_ | status defines the observed state of ActivationTaskRegistration |  | Optional: \{\} <br /> |


#### ActivationTaskRegistrationList



ActivationTaskRegistrationList contains a list of ActivationTaskRegistration





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ActivationTaskRegistrationList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[ActivationTaskRegistration](#activationtaskregistration) array_ |  |  |  |


#### ActivationTaskRegistrationSpec



ActivationTaskRegistrationSpec defines the desired state of ActivationTaskRegistration



_Appears in:_
- [ActivationTaskRegistration](#activationtaskregistration)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `type` _string_ | INSERT ADDITIONAL SPEC FIELDS - desired state of cluster<br />Important: Run "make" to regenerate code after modifying this file<br />The following markers will use OpenAPI v3 schema to validate the value<br />More info: https://book.kubebuilder.io/reference/markers/crd-validation.html |  |  |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ |  |  |  |
| `succeeds` _string array_ |  |  |  |
| `precedes` _string array_ |  |  |  |


#### ActivationTaskRegistrationStatus



ActivationTaskRegistrationStatus defines the observed state of ActivationTaskRegistration.



_Appears in:_
- [ActivationTaskRegistration](#activationtaskregistration)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | conditions represent the current state of the ActivationTaskRegistration resource.<br />Each condition has a unique type and reflects the status of a specific aspect of the resource.<br />Standard condition types include:<br />- "Available": the resource is fully functional<br />- "Progressing": the resource is being created or updated<br />- "Degraded": the resource failed to reach or maintain its desired state<br />The status of each condition is one of True, False, or Unknown. |  | Optional: \{\} <br /> |


#### ArtifactDeployment



ArtifactDeployment is the Schema for the artifactdeployments API.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ArtifactDeployment` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[ArtifactDeploymentSpec](#artifactdeploymentspec)_ | Spec defines the desired state of the ArtifactDeployment and is immutable after it has been set |  | Optional: \{\} <br /> |
| `status` _[ArtifactDeploymentStatus](#artifactdeploymentstatus)_ |  |  |  |


#### ArtifactDeploymentList



ArtifactDeploymentList contains a list of ArtifactDeployment.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ArtifactDeploymentList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[ArtifactDeployment](#artifactdeployment) array_ |  |  |  |


#### ArtifactDeploymentSpec



ArtifactDeploymentSpec defines the desired state of an ArtifactDeployment. It describes the artifact to be deployed,
optional post-deployment tasks, and optional metadata derived from an OCM ComponentVersion. A deployer interprets
the specification according to the artifact type in Manifest.Type.



_Appears in:_
- [ArtifactDeployment](#artifactdeployment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `artifactType` _[ArtifactType](#artifacttype)_ | ArtifactType identifies which type of artifact is represented in the ArtifactDeployment. It must match the<br />syntax defined in section 1.1 of the deployer specification. |  | Pattern: `^[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?\.(?:[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?$` <br /> |
| `taskManifests` _[TaskManifest](#taskmanifest) array_ | TaskManifests describes optional post-deployment tasks (commonly used for vector migrations such as database<br />schema updates). Tasks are executed after the artifact has been deployed and may form a dependency graph via<br />DependsOn. |  |  |
| `component` _[OCMComponent](#ocmcomponent)_ | Component contains OCM metadata associated with the artifact. This is a simplified mapping of the OCM ComponentVersion. |  |  |


#### ArtifactDeploymentStatus



ArtifactDeploymentStatus defines the observed state of ArtifactDeployment.



_Appears in:_
- [ArtifactDeployment](#artifactdeployment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `observedGeneration` _integer_ | ObservedGeneration is the last observed generation. |  | Optional: \{\} <br /> |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | Conditions describes the state of the deployment lifecycle. The following conditions are expected:<br />  - ArtifactFetched: the artifact was successfully retrieved<br />  - ArtifactDeployed: the artifact was successfully deployed<br />  - AppHealthy: the deployer reports the workload as healthy<br />Conditions progress in a linear order:<br />ArtifactFetched -> ArtifactDeployed -> AppHealthy |  | Optional: \{\} <br /> |
| `deploymentResult` _[DeploymentResult](#deploymentresult) array_ | DeploymentResults captures structured outputs produced by the deployer during the deployment process—such as<br />computed DNS names, service endpoints, generated configuration, or other workload-specific details.<br />Results should be treated as immutable for a given generation and may be consumed by later stages of a vector<br />rollout (e.g., routing configuration).<br />Results are unique by (name, type). |  | Optional: \{\} <br /> |


#### ArtifactType

_Underlying type:_ _string_

ArtifactType is a type-and-domain identifier for a deployer's artifactType contract. Its syntax is defined in
section 1.1 of conformance/specs/deployer.md. It is encouraged to use MustArtifactType for construction.



_Appears in:_
- [ArtifactDeploymentSpec](#artifactdeploymentspec)
- [DeploymentTargetSpec](#deploymenttargetspec)
- [LocalArtifactDeploymentReference](#localartifactdeploymentreference)
- [VectorActivationSpec](#vectoractivationspec)
- [VectorDataSpec](#vectordataspec)
- [VectorDeploymentStatus](#vectordeploymentstatus)







#### Component



Component defines a component of a VectorTemplate.
A struct is used for future expansion.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ |  |  |  |


#### ComponentDeploymentResults

_Underlying type:_ _[DeploymentResult](#deploymentresult)_

ComponentDeploymentResults lists the deployment results emitted by a single component.

_Validation:_
- MaxItems: 16

_Appears in:_
- [VectorDataSpec](#vectordataspec)
- [VectorDeploymentStatus](#vectordeploymentstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name identifies the result. |  | MaxLength: 253 <br /> |
| `type` _string_ | Type describes the structure contained in Spec. Each deployer may define multiple result types. |  | MaxLength: 63 <br /> |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Spec contains deployer-specific structured data. Its format is determined by the Type field. |  |  |


#### CredentialRef



CredentialRef references a Secret in the same namespace as the holding resource.



_Appears in:_
- [OCMCredentials](#ocmcredentials)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ |  |  | MinLength: 1 <br /> |


#### Credentials



Credentials holds credentials for various purposes — for example OCM
repository access and signing/verification key material.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `ocm` _[OCMCredentials](#ocmcredentials)_ |  |  | Optional: \{\} <br /> |


#### DeletionPolicy

_Underlying type:_ _string_

DeletionPolicy controls what happens to the managed namespace when the owning
Project or Landscape is deleted.



_Appears in:_
- [LandscapeSpec](#landscapespec)
- [ProjectSpec](#projectspec)

| Field | Description |
| --- | --- |
| `Delete` | DeletionPolicyDelete deletes the namespace together with the resource.<br /> |
| `Orphan` | DeletionPolicyOrphan leaves the namespace in place and only strips the<br />konfidence.cloud/* management labels.<br /> |


#### DeployerReadinessStatus



DeployerReadinessStatus is a deployer's self-reported readiness for a VectorData instance.
Deployers write their own entry in VectorData.Status.DeployerReports keyed by their ArtifactType.
Core reads all entries, compares against Spec.ArtifactTypes, and sets the Ready condition.



_Appears in:_
- [VectorDataStatus](#vectordatastatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `ready` _boolean_ | Ready is true when the deployer has successfully completed its VectorData-related work. |  |  |
| `reason` _string_ | Reason is a CamelCase word summarising why Ready is in its current state. |  | Optional: \{\} <br /> |
| `message` _string_ | Message is a human-readable description of the current state. |  | Optional: \{\} <br /> |
| `lastTransitionTime` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#time-v1-meta)_ | LastTransitionTime is when Ready last changed. |  |  |


#### DeploymentResult



DeploymentResult contains a single output produced by a deployer. These results are used to transport information
from the deployer to later phases of the vector lifecycle.



_Appears in:_
- [ArtifactDeploymentStatus](#artifactdeploymentstatus)
- [ComponentDeploymentResults](#componentdeploymentresults)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name identifies the result. |  | MaxLength: 253 <br /> |
| `type` _string_ | Type describes the structure contained in Spec. Each deployer may define multiple result types. |  | MaxLength: 63 <br /> |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Spec contains deployer-specific structured data. Its format is determined by the Type field. |  |  |


#### DeploymentTarget



DeploymentTarget is the Schema for the deploymenttargets API. A DeploymentTarget
configures a concrete deployment destination within a landscape for a specific
artifact type. It is namespace-scoped and created in landscape namespaces.
At most one DeploymentTarget for a given artifact type is allowed in a namespace.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `DeploymentTarget` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[DeploymentTargetSpec](#deploymenttargetspec)_ |  |  |  |
| `status` _[DeploymentTargetStatus](#deploymenttargetstatus)_ |  |  |  |


#### DeploymentTargetList



DeploymentTargetList contains a list of DeploymentTarget.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `DeploymentTargetList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[DeploymentTarget](#deploymenttarget) array_ |  |  |  |


#### DeploymentTargetSpec



DeploymentTargetSpec defines the desired state of DeploymentTarget.



_Appears in:_
- [DeploymentTarget](#deploymenttarget)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `artifactType` _[ArtifactType](#artifacttype)_ | ArtifactType identifies which type of artifact should be deployed to the specified target. It must match the<br />syntax defined in section 1.1 of the deployer specification.<br />The ArtifactType is selected by a deployer whose controllers are responsible for reconciling the<br />DeploymentTarget resource. If there is no deployer covering the given ArtifactType, the DeploymentTarget<br />will never become ready. ArtifactType is immutable because changing it may transfer ownership of the<br />DeploymentTarget to a different controller.<br />Currently, Konfidence only supports one DeploymentTarget per ArtifactType in a landscape, so this field should<br />be unique across all DeploymentTargets in the same landscape namespace. If multiple DeploymentTargets with the<br />same ArtifactType exist in a single landscape namespace, deployers may fail their deployments, as they cannot<br />determine which DeploymentTarget takes precedence. |  | Pattern: `^[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?\.(?:[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]\{0,61\}[a-z0-9])?$` <br />Required: \{\} <br /> |
| `parameters` _[Parameters](#parameters)_ | Parameters define how to connect to the target runtime described by this DeploymentTarget. It may point to<br />deployer-specific configuration containing connection details, credentials and further settings required to<br />connect to the target runtime. Their structure and interpretation are defined by the deployer that owns ArtifactType. |  | Optional: \{\} <br /> |


#### DeploymentTargetStatus



DeploymentTargetStatus defines the state observed by the responsible deployer.



_Appears in:_
- [DeploymentTarget](#deploymenttarget)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `controller` _string_ | Controller identifies the deployer and release version reporting this status. |  | Optional: \{\} <br /> |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  | Optional: \{\} <br /> |




#### GlobMatch

_Underlying type:_ _string_

GlobMatch is a claim-value match pattern using glob semantics, where "*"
matches any run of characters (for example "repo:konfidence-project/*").

_Validation:_
- MaxLength: 512

_Appears in:_
- [JWKSSubject](#jwkssubject)



#### JWKSSubject



JWKSSubject matches a workload token issued by a trusted OIDC provider,
narrowed to a required audience and at least one token claim.



_Appears in:_
- [Subject](#subject)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `endpoint` _string_ | Endpoint is the OIDC discovery endpoint (the provider's<br />".well-known/openid-configuration" URL) used to resolve the signing keys<br />that the presented token is verified against. |  | MaxLength: 2048 <br />Pattern: `^https://.*$` <br /> |
| `audience` _string_ | Audience is the value the token's "aud" claim must carry. It is required<br />so that a token minted for a different service cannot be replayed against<br />Konfidence: the token is accepted only if it was issued for this audience. |  | MaxLength: 512 <br />MinLength: 1 <br /> |
| `claims` _object (keys:string, values:[GlobMatch](#globmatch))_ | Claims narrows the match to tokens whose claims match the given patterns.<br />It maps a claim name (for example "sub", "repository" or "ref") to a<br />glob pattern the claim value must match; all listed claims must match<br />(AND). At least one claim is required so a subject cannot inadvertently<br />match every token a provider issues. |  | MaxProperties: 32 <br />MinProperties: 1 <br /> |


#### Landscape



Landscape is the Schema for the landscapes API. A Landscape owns a dedicated
namespace that serves as a deployment target for vectors. Landscapes must be
created in project namespaces. The landscape name is capped at 46 characters
so the derived namespace name stays within the 63-character Kubernetes limits.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `Landscape` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[LandscapeSpec](#landscapespec)_ |  |  |  |
| `status` _[LandscapeStatus](#landscapestatus)_ |  |  |  |


#### LandscapeList



LandscapeList contains a list of Landscape.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `LandscapeList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[Landscape](#landscape) array_ |  |  |  |


#### LandscapeSpec



LandscapeSpec defines the desired state of Landscape.

The transition rule catches namespace being set or unset after creation;
changing a set namespace is caught by the field-level rule. The two rules
are split to stay within the CEL cost budget of the schema.



_Appears in:_
- [Landscape](#landscape)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `displayName` _string_ | DisplayName is the human-readable name of the landscape, shown in user<br />interfaces. It does not affect the namespace name or any label, and it<br />may be changed at any time. |  | MaxLength: 253 <br />MinLength: 1 <br />Optional: \{\} <br /> |
| `namespace` _string_ | Namespace overrides the name of the namespace created for this landscape.<br />When unset it defaults to `kden-l-<landscape-name>-<hash>`. It is<br />immutable once the Landscape exists, because the namespace and everything<br />it holds are bound to this name. |  | MaxLength: 63 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$` <br />Optional: \{\} <br /> |
| `namespacePolicy` _[NamespacePolicy](#namespacepolicy)_ | NamespacePolicy controls how the landscape namespace is taken over. Create<br />(the default) creates it and errors on conflict; Adopt takes over an<br />existing namespace and requires both that namespace to already exist and<br />spec.namespace to be set, so the adopted namespace is named explicitly. It<br />is immutable once the Landscape exists, because it only governs how the<br />namespace is first acquired and has no effect once ownership is settled. | Create | Enum: [Create Adopt] <br />Optional: \{\} <br /> |
| `deletionPolicy` _[DeletionPolicy](#deletionpolicy)_ | DeletionPolicy controls what happens to the landscape namespace when the<br />Landscape is deleted. Orphan (the default) keeps the namespace and strips<br />its management labels; Delete removes the namespace with the Landscape. | Orphan | Enum: [Delete Orphan] <br />Optional: \{\} <br /> |


#### LandscapeStatus



LandscapeStatus defines the observed state of Landscape.



_Appears in:_
- [Landscape](#landscape)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `namespace` _string_ | Namespace is the name of the namespace managed for this landscape. |  | Optional: \{\} <br /> |
| `projectName` _string_ | ProjectName is the name of the project this landscape belongs to,<br />derived from the namespace where the Landscape CR was created. |  | Optional: \{\} <br /> |


#### LocalArtifactDeploymentReference



LocalArtifactDeploymentReference holds a reference to an ArtifactDeployment in the same namespace.



_Appears in:_
- [VectorDeploymentStatus](#vectordeploymentstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name	is the name of the ArtifactDeployment. Required. |  |  |
| `artifactType` _[ArtifactType](#artifacttype)_ | ArtifactType is the artifact type handled by the deployer for this ArtifactDeployment.<br />Set by core at creation time; used to populate VectorData.Spec.ArtifactTypes. |  | Optional: \{\} <br /> |
| `collisionCount` _integer_ | CollisionCount salts the ArtifactDeployment name hash to recover from a<br />(rare) hash collision with a different artifact. nil and 0 both mean "no<br />salt" and yield the original, unsalted name. Once bumped it is permanent<br />for this artifact slot. Mirrors Deployment.Status.CollisionCount. |  | Optional: \{\} <br /> |


#### LocalObjectReference



LocalObjectReference references an object by name within the same namespace as the parent.



_Appears in:_
- [StageVersionStatus](#stageversionstatus)
- [VectorDeploymentStatus](#vectordeploymentstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name of the referenced object. |  |  |


#### NamespacePolicy

_Underlying type:_ _string_

NamespacePolicy controls how a controller takes ownership of its managed namespace.



_Appears in:_
- [LandscapeSpec](#landscapespec)
- [ProjectSpec](#projectspec)

| Field | Description |
| --- | --- |
| `Create` | NamespacePolicyCreate creates the namespace and errors if one with the<br />target name already exists and is not managed by this resource.<br /> |
| `Adopt` | NamespacePolicyAdopt takes over a pre-existing namespace by writing the<br />management labels onto it. A namespace owned by a different Project or<br />Landscape is refused, and a missing namespace is a retryable error.<br /> |


#### OCMComponent



OCMComponent is a wrapper around the OCM ComponentVersion. It can be used to attach additional metadata to an ArtifactDeployment.



_Appears in:_
- [ArtifactDeploymentSpec](#artifactdeploymentspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name is the OCM ComponentVersion name. |  |  |
| `version` _string_ | Version is the OCM ComponentVersion version. |  | Optional: \{\} <br /> |
| `repository` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Repository is the OCM repository specification for the component version, serialized the same<br />way the OCM runtime serializes repository specs (e.g. \{"type":"OCIRepository/v1","baseUrl":...\}).<br />Deployers use it to open the hosting repository for localBlob resources and other repo-anchored reads. |  | Optional: \{\} <br /> |
| `descriptor` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Descriptor holds the full OCM component version descriptor.<br />Konfidence-internal resources (artifact manifest, task manifests) are stripped before storage.<br />Deployers iterate Descriptor.Component.Resources directly to access all resources, their<br />access specs, labels, and digests. |  | Schemaless: \{\} <br />Optional: \{\} <br /> |


#### OCMCredentials



OCMCredentials lists Secrets holding `.ocmconfig` or `.dockerconfigjson` data.
All references are same-namespace.



_Appears in:_
- [Credentials](#credentials)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `refs` _[CredentialRef](#credentialref) array_ |  |  | MinItems: 1 <br /> |


#### Parameters



Parameters reference a resource containing deployer-specific configuration for connecting to the target runtime.
The referenced resource's structure and interpretation are defined by the deployer responsible for the
DeploymentTarget's ArtifactType.



_Appears in:_
- [DeploymentTargetSpec](#deploymenttargetspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiGroup` _string_ | APIGroup is the group for the resource being referenced.<br />Defaults to the core API group ("") for Secret and ConfigMap.<br />For deployer-specific CRDs, set this to the appropriate API group. |  | Optional: \{\} <br /> |
| `kind` _string_ | Kind is the resource kind (e.g., "Secret", "ConfigMap", or a deployer-specific kind). |  | MaxLength: 63 <br />MinLength: 1 <br />Required: \{\} <br /> |
| `name` _string_ | Name is the name of the referenced resource. |  | MaxLength: 253 <br />MinLength: 1 <br />Required: \{\} <br /> |


#### Project



Project is the Schema for the projects API. A Project owns a dedicated
namespace that stores the project's resources. The project name is
capped at 56 characters so the derived namespace name and label values
stay within the 63-character Kubernetes limits.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `Project` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[ProjectSpec](#projectspec)_ |  |  |  |
| `status` _[ProjectStatus](#projectstatus)_ |  |  |  |


#### ProjectList



ProjectList contains a list of Project.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `ProjectList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[Project](#project) array_ |  |  |  |


#### ProjectSpec



ProjectSpec defines the desired state of Project.

The transition rule catches namespace being set or unset after creation;
changing a set namespace is caught by the field-level rule. The two rules
are split to stay within the CEL cost budget of the schema.



_Appears in:_
- [Project](#project)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `displayName` _string_ | DisplayName is the human-readable name of the project, shown in user<br />interfaces. It does not affect the namespace name or any label, and it<br />may be changed at any time. |  | MaxLength: 253 <br />MinLength: 1 <br />Optional: \{\} <br /> |
| `namespace` _string_ | Namespace overrides the name of the namespace created for this project.<br />When unset it defaults to `kden-p-<project-name>`. It is immutable<br />once the Project exists, because the namespace and everything it holds<br />are bound to this name. |  | MaxLength: 63 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$` <br />Optional: \{\} <br /> |
| `namespacePolicy` _[NamespacePolicy](#namespacepolicy)_ | NamespacePolicy controls how the project namespace is taken over. Create<br />(the default) creates it and errors on conflict; Adopt takes over an<br />existing namespace and requires both that namespace to already exist and<br />spec.namespace to be set, so the adopted namespace is named explicitly. It<br />is immutable once the Project exists, because it only governs how the<br />namespace is first acquired and has no effect once ownership is settled. | Create | Enum: [Create Adopt] <br />Optional: \{\} <br /> |
| `deletionPolicy` _[DeletionPolicy](#deletionpolicy)_ | DeletionPolicy controls what happens to the project namespace when the<br />Project is deleted. Orphan (the default) keeps the namespace and strips<br />its management labels; Delete removes the namespace with the Project. | Orphan | Enum: [Delete Orphan] <br />Optional: \{\} <br /> |
| `roleBindings` _object (keys:string, values:[Subjects](#subjects))_ | RoleBindings grants project roles to callers. It maps a role name to the<br />list of subjects that hold that role; a caller holds the role if any<br />subject in the list matches (OR). The role names are a fixed, well-known<br />set for now (for example "admin", "pm", "dev"), but the field is a map so<br />the set can be extended without a schema change. See the Project<br />multi-tenancy ADR for the meaning of each role and the authorization flow.<br />RoleBindings is currently schema-only: no authorization is enforced yet. |  | MaxProperties: 32 <br />Optional: \{\} <br /> |


#### ProjectStatus



ProjectStatus defines the observed state of Project.



_Appears in:_
- [Project](#project)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `namespace` _string_ | Namespace is the name of the namespace managed for this project. |  | Optional: \{\} <br /> |


#### PromotionGate



PromotionGate declares a gate a promotion must pass before it executes.



_Appears in:_
- [VectorPromotionConfigSpec](#vectorpromotionconfigspec)
- [VectorPromotionSpec](#vectorpromotionspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `type` _string_ | Type identifies the gate as `<gate-name>.<owner-domain>`, for example<br />`explicit-approval.konfidence.cloud` or `e2e-tests.example.com`. The<br />first label names the gate, the remaining labels name the party that<br />owns the gate type and ships its writer. The promotion controller never<br />interprets the type; it only tracks whether the gate is satisfied. |  | MaxLength: 253 <br />MinLength: 1 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)\{2,\}$` <br /> |


#### PromotionGateState

_Underlying type:_ _string_

PromotionGateState is the state of a single promotion gate.

_Validation:_
- Enum: [Pending Satisfied Error]

_Appears in:_
- [PromotionGateStatus](#promotiongatestatus)

| Field | Description |
| --- | --- |
| `Pending` | PromotionGateStatePending means the gate is still open.<br /> |
| `Satisfied` | PromotionGateStateSatisfied means the gate has passed.<br /> |
| `Error` | PromotionGateStateError means the gate writer detected a problem (e.g. a<br />misconfiguration) that keeps the gate from ever passing as is.<br /> |


#### PromotionGateStatus



PromotionGateStatus reports the state of one declared gate together with
its provenance: who set it, when, and why.



_Appears in:_
- [VectorPromotionStatus](#vectorpromotionstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `type` _string_ | Type is the gate type this entry reports on. |  | MaxLength: 253 <br />MinLength: 1 <br /> |
| `state` _[PromotionGateState](#promotiongatestate)_ | State is the current state of the gate. |  | Enum: [Pending Satisfied Error] <br /> |
| `reason` _string_ | Reason is a machine-readable CamelCase reason for the latest state change. |  | MaxLength: 1024 <br />Optional: \{\} <br /> |
| `message` _string_ | Message is a human-readable description of the latest state change,<br />e.g. what is misconfigured when State is `Error`. |  | MaxLength: 32768 <br />Optional: \{\} <br /> |
| `setBy` _string_ | SetBy is the entity that last set the gate state: a controller name or,<br />for human actions, the authenticated subject. The value is advisory and<br />not a security boundary. |  | Optional: \{\} <br /> |
| `setAt` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#time-v1-meta)_ | SetAt is the time the gate state was last set. |  | Optional: \{\} <br /> |


#### PromotionOverride



PromotionOverride records an operator decision that overrides the normal
gate flow, together with its provenance: who, when, and why.



_Appears in:_
- [VectorPromotionStatus](#vectorpromotionstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `type` _[PromotionOverrideType](#promotionoverridetype)_ | Type is the operator decision. |  | Enum: [Reject BypassGates] <br /> |
| `setBy` _string_ | SetBy is the authenticated subject that made the decision. |  | MaxLength: 1024 <br />MinLength: 1 <br /> |
| `setAt` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#time-v1-meta)_ | SetAt is the time the decision was made. |  |  |
| `reason` _string_ | Reason is the operator's justification for the decision. |  | MaxLength: 1024 <br />MinLength: 1 <br /> |


#### PromotionOverrideType

_Underlying type:_ _string_

PromotionOverrideType is the operator decision recorded in `status.override`.

_Validation:_
- Enum: [Reject BypassGates]

_Appears in:_
- [PromotionOverride](#promotionoverride)

| Field | Description |
| --- | --- |
| `Reject` | PromotionOverrideTypeReject terminally rejects a waiting promotion.<br /> |
| `BypassGates` | PromotionOverrideTypeBypassGates lets a waiting promotion proceed to execution regardless of its gates.<br /> |


#### PromotionSourceReference



PromotionSourceReference identifies the in-cluster resource whose current
vector is promoted from. The source is resolved by the config reconciler,
which pins the concrete vector into `VectorPromotionSpec.Vector`; the
execution controller never reads it.



_Appears in:_
- [VectorPromotionConfigSpec](#vectorpromotionconfigspec)
- [VectorPromotionSpec](#vectorpromotionspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `kind` _string_ | Kind is the kind of the source resource. |  | Enum: [VectorTemplate Stage] <br /> |
| `name` _string_ | Name is the name of the source resource. |  | MaxLength: 253 <br />MinLength: 1 <br /> |
| `landscape` _string_ | Landscape is the `metadata.name` of the `Landscape` in the config's<br />namespace (not its managed namespace) whose namespace hosts the<br />referenced `Stage`. Required for `Stage` references; must be omitted<br />for `VectorTemplate` references, which are resolved in the config's<br />namespace. |  | MaxLength: 63 <br />MinLength: 1 <br />Optional: \{\} <br /> |


#### PromotionTargetReference



PromotionTargetReference identifies the `Stage` whose `spec.vector` is the
promotion target.



_Appears in:_
- [VectorPromotionConfigSpec](#vectorpromotionconfigspec)
- [VectorPromotionSpec](#vectorpromotionspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `kind` _string_ | Kind is the kind of the target resource. Only `Stage` is supported. |  | Enum: [Stage] <br /> |
| `name` _string_ | Name is the name of the target `Stage`. |  | MaxLength: 253 <br />MinLength: 1 <br /> |
| `landscape` _string_ | Landscape is the `metadata.name` of the `Landscape` in the config's<br />namespace (not its managed namespace) whose namespace hosts the target<br />`Stage`. |  | MaxLength: 63 <br />MinLength: 1 <br /> |


#### SessionSubject



SessionSubject matches an interactive user by group membership.



_Appears in:_
- [Subject](#subject)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `memberOf` _string array_ | MemberOf lists the groups that grant the role. Membership in any one of<br />the listed groups is sufficient to match (OR). |  | MaxItems: 64 <br />MinItems: 1 <br />items:MaxLength: 253 <br /> |


#### Sign



Sign lists signatures the controller produces on every descriptor it
writes. Absence on a spec disables signing.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `signatures` _[Signature](#signature) array_ |  |  | MinItems: 1 <br /> |


#### Signature



Signature pins parameters of one named signature on a component
descriptor. Used both for verification (matched against the fetched
descriptor) and for signing (overrides defaults of the emitted
signature).



_Appears in:_
- [Sign](#sign)
- [Verify](#verify)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name is the unique identifier for this signature. |  | MinLength: 1 <br /> |
| `algorithm` _string_ | Algorithm specifies the RSA signing algorithm.<br />When omitted, RSASSA-PSS is used.<br />Valid values: RSASSA-PSS, RSASSA-PKCS1-V1_5. |  | Optional: \{\} <br /> |
| `signatureMediaType` _string_ | SignatureMediaType specifies the encoding format for the signature bytes.<br />When omitted, application/x-pem-file (PEM) is used.<br />Valid values: application/x-pem-file, application/vnd.ocm.signature.rsa.pss,<br />application/vnd.ocm.signature.rsa. |  | Optional: \{\} <br /> |
| `hashAlgorithm` _string_ | HashAlgorithm specifies the digest algorithm used when hashing the component descriptor.<br />When omitted, SHA-256 is used.<br />Valid values: SHA-256, SHA-512. |  | Optional: \{\} <br /> |
| `normalisationAlgorithm` _string_ | NormalisationAlgorithm specifies the normalisation scheme applied to the descriptor<br />before hashing.<br />When omitted, jsonNormalisation/v4alpha1 is used.<br />Valid values: jsonNormalisation/v4alpha1. |  | Optional: \{\} <br /> |
| `issuer` _string_ | Issuer pins the expected certificate issuer DN for PEM-encoded signatures.<br />On the sign path the value is stamped into the descriptor alongside the signature,<br />so it is enforced automatically on the verify path even without an explicit pin here.<br />On the verify path, when set, this value overrides whatever the descriptor stored and<br />the handler rejects any signature whose leaf certificate issuer DN does not match.<br />When omitted on both paths the issuer field stays empty and no DN check is performed.<br />Must be non-empty when present. |  | Optional: \{\} <br /> |


#### Stage



Stage is the Schema for the stages API.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `Stage` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[StageSpec](#stagespec)_ |  |  |  |
| `status` _[StageStatus](#stagestatus)_ |  |  |  |


#### StageList



StageList contains a list of Stage.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `StageList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[Stage](#stage) array_ |  |  |  |


#### StageReference



StageReference holds a reference to a Stage in the same namespace.



_Appears in:_
- [StageVersionSpec](#stageversionspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name is the name of the Stage. Required. |  |  |


#### StageSpec



StageSpec defines the desired state of Stage.



_Appears in:_
- [Stage](#stage)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `vector` _string_ | Vector points to the OCM component version that contains the deployment vector for this stage. |  | MinLength: 1 <br />Optional: \{\} <br /> |


#### StageStatus



StageStatus defines the observed state of Stage.



_Appears in:_
- [Stage](#stage)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `vectorHistory` _string array_ |  |  |  |
| `latestVectorDeploymentRef` _[TypedObjectReference](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#typedobjectreference-v1-core)_ |  |  |  |
| `activeStageVersion` _[StageVersionReference](#stageversionreference)_ | ActiveStageVersion references the StageVersion whose vector is currently<br />active on this stage, mirrored from the stage's active StageVersionUsage. |  | Optional: \{\} <br /> |


#### StageVersion



StageVersion is the Schema for the stageversions API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `StageVersion` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[StageVersionSpec](#stageversionspec)_ | Spec defines the desired state of the StageVersion and is immutable after it has been set |  | Optional: \{\} <br />Required: \{\} <br /> |
| `status` _[StageVersionStatus](#stageversionstatus)_ | status defines the observed state of StageVersion |  | Optional: \{\} <br /> |


#### StageVersionList



StageVersionList contains a list of StageVersion





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `StageVersionList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[StageVersion](#stageversion) array_ |  |  |  |


#### StageVersionReference



StageVersionReference holds a reference to a StageVersion in the same namespace.



_Appears in:_
- [StageStatus](#stagestatus)
- [StageVersionUsageSpec](#stageversionusagespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name is the name of the StageVersion. Required. |  |  |


#### StageVersionSpec



StageVersionSpec defines the desired state of StageVersion



_Appears in:_
- [StageVersion](#stageversion)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `vector` _string_ | Vector points to the OCM component version that contains the deployment vector for this stage. |  | MinLength: 1 <br /> |
| `stageGeneration` _integer_ | the object generation of the stage that created this stage version |  | Minimum: 1 <br /> |
| `stageRef` _[StageReference](#stagereference)_ | stageRef references the Stage this StageVersion belongs to |  |  |


#### StageVersionStatus



StageVersionStatus defines the observed state of StageVersion.



_Appears in:_
- [StageVersion](#stageversion)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `vectorDeploymentRef` _[LocalObjectReference](#localobjectreference)_ | VectorDeploymentRef references the VectorDeployment created for this<br />StageVersion. It is absent until creation succeeds. |  | Optional: \{\} <br /> |


#### StageVersionUsage



StageVersionUsage is the Schema for the stageversionusages API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `StageVersionUsage` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[StageVersionUsageSpec](#stageversionusagespec)_ | spec defines the desired state of StageVersionUsage |  | ExactlyOneOf: [stageVersionRef stageVersionSelector] <br />Required: \{\} <br /> |
| `status` _[StageVersionUsageStatus](#stageversionusagestatus)_ | status defines the observed state of StageVersionUsage |  | Optional: \{\} <br /> |


#### StageVersionUsageList



StageVersionUsageList contains a list of StageVersionUsage





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `StageVersionUsageList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[StageVersionUsage](#stageversionusage) array_ |  |  |  |


#### StageVersionUsageSpec



StageVersionUsageSpec defines the desired state of StageVersionUsage

_Validation:_
- ExactlyOneOf: [stageVersionRef stageVersionSelector]

_Appears in:_
- [StageVersionUsage](#stageversionusage)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `reason` _string_ | Reason is human-readable description of why this StageVersion is in use, e.g. "executing vector migrations", "latest vector for stage xyz", |  | Optional: \{\} <br /> |
| `stageVersionRef` _[StageVersionReference](#stageversionreference)_ | StageVersionRef references a stageVersion |  | Optional: \{\} <br /> |
| `stageVersionSelector` _[LabelSelector](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#labelselector-v1-meta)_ | StageVersionSelector is a label selector to find a StageVersion when name is not provided. |  | Optional: \{\} <br /> |


#### StageVersionUsageStatus



StageVersionUsageStatus defines the observed state of StageVersionUsage.



_Appears in:_
- [StageVersionUsage](#stageversionusage)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `resolvedStageVersions` _string array_ | ResolvedStageVersions contains the names of all resolved stageVersion resources specified by either stageVersionRef or StageVersionSelector |  |  |


#### Subject



Subject identifies who is granted a role. Exactly one identity source
(session or jwks) must be set.



_Appears in:_
- [Subjects](#subjects)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `session` _[SessionSubject](#sessionsubject)_ | Session matches an interactively authenticated user by group membership,<br />for example a person signed in through the identity provider. |  | Optional: \{\} <br /> |
| `jwks` _[JWKSSubject](#jwkssubject)_ | JWKS matches a workload identity presenting a token signed by a trusted<br />OIDC provider, for example a CI pipeline's OIDC token. |  | Optional: \{\} <br /> |


#### Subjects

_Underlying type:_ _[Subject](#subject)_

Subjects is the list of subjects that hold a role. A caller holds the role
if any subject matches (OR).

_Validation:_
- MaxItems: 32
- MinItems: 1

_Appears in:_
- [ProjectSpec](#projectspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `session` _[SessionSubject](#sessionsubject)_ | Session matches an interactively authenticated user by group membership,<br />for example a person signed in through the identity provider. |  | Optional: \{\} <br /> |
| `jwks` _[JWKSSubject](#jwkssubject)_ | JWKS matches a workload identity presenting a token signed by a trusted<br />OIDC provider, for example a CI pipeline's OIDC token. |  | Optional: \{\} <br /> |


#### TaskExecution



TaskExecution is the Schema for the taskexecutions API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `TaskExecution` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[TaskExecutionSpec](#taskexecutionspec)_ | spec defines the desired state of TaskExecution |  | Required: \{\} <br /> |
| `status` _[TaskExecutionStatus](#taskexecutionstatus)_ | status defines the observed state of TaskExecution |  | Optional: \{\} <br /> |


#### TaskExecutionList



TaskExecutionList contains a list of TaskExecution





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `TaskExecutionList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[TaskExecution](#taskexecution) array_ |  |  |  |


#### TaskExecutionSpec



TaskExecutionSpec defines the desired state of TaskExecution



_Appears in:_
- [TaskExecution](#taskexecution)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ |  |  |  |
| `type` _string_ |  |  |  |
| `dependsOn` _string array_ |  |  |  |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ |  |  |  |


#### TaskExecutionStatus



TaskExecutionStatus defines the observed state of TaskExecution.



_Appears in:_
- [TaskExecution](#taskexecution)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |


#### TaskManifest



TaskManifest defines a post-deployment task that is executed after the artifact has been deployed. Tasks are
commonly used for vector migrations (such as database schema changes) but may represent any post-deployment action.

Tasks form a directed acyclic graph (DAG) at the *vector level* rather than only within a single ArtifactDeployment.
A task may depend on tasks belonging to other microservices or artifacts in the same VectorDeployment. These
cross-artifact dependencies allow defining a globally ordered migration or transformation workflow.

The controller responsible for the task type interprets the Spec field and performs the execution once all declared
dependencies have completed successfully.



_Appears in:_
- [ArtifactDeploymentSpec](#artifactdeploymentspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | Name uniquely identifies this task within the entire vector. This name may be referenced by other tasks across<br />different artifacts. |  |  |
| `type` _string_ | Type specifies the task controller or execution runtime (e.g. "k8s-job", or any custom task runtime). Different<br />task types correspond to different task controllers, each interpreting the Spec field according to their own semantics. |  |  |
| `dependsOn` _string array_ | DependsOn lists names of other tasks that must complete before this task may run. Dependencies may reference<br />tasks within the same artifact or any other artifact that participates in the same VectorDeployment, allowing the<br />formation of a vector-wide DAG. |  | Optional: \{\} <br /> |
| `spec` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Spec contains task-specific configuration. The structure depends on the task Type and is interpreted by the<br />corresponding task controller. |  |  |


#### VectorActivation



VectorActivation is the Schema for the vectoractivations API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorActivation` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[VectorActivationSpec](#vectoractivationspec)_ | spec defines the desired state of VectorActivation |  | Required: \{\} <br /> |
| `status` _[VectorActivationStatus](#vectoractivationstatus)_ | status defines the observed state of VectorActivation |  | Optional: \{\} <br /> |


#### VectorActivationList



VectorActivationList contains a list of VectorActivation





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorActivationList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorActivation](#vectoractivation) array_ |  |  |  |


#### VectorActivationSpec



VectorActivationSpec defines the desired state of VectorActivation



_Appears in:_
- [VectorActivation](#vectoractivation)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `stage` _string_ |  |  |  |
| `stageVersion` _string_ |  |  |  |
| `vector` _string_ | Vector points to the OCM component version that contains the deployment vector for this stage. |  |  |
| `vectorDeployment` _string_ |  |  |  |
| `artifactTypes` _[ArtifactType](#artifacttype) array_ | ArtifactTypes lists the fully qualified artifact types of the vector deployment being activated. |  | Optional: \{\} <br /> |


#### VectorActivationStatus



VectorActivationStatus defines the observed state of VectorActivation.



_Appears in:_
- [VectorActivation](#vectoractivation)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |


#### VectorConfig



VectorConfig defines feature flags and authored configuration values for a vector.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `features` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Features define the feature flags. |  |  |
| `authored` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Authored define the authored configuration values. |  |  |


#### VectorData



VectorData is the schema for the vectordata API.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorData` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[VectorDataSpec](#vectordataspec)_ |  |  | Optional: \{\} <br /> |
| `status` _[VectorDataStatus](#vectordatastatus)_ |  |  |  |


#### VectorDataList









| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorDataList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorData](#vectordata) array_ |  |  |  |


#### VectorDataSpec



VectorDataSpec is the LCP→landscape-orchestrator contract for vector-scoped data.
The vector deployment controller resolves the OCM envelope `{features, authored}`, aggregates per-AD
DeploymentResults, and records the set of deployers expected to contribute readiness.
Each deployer reports its own readiness via DeployerReports on the status subresource.
Core aggregates those reports and sets the Ready condition once all expected deployers have reported.



_Appears in:_
- [VectorData](#vectordata)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `features` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Features carries the optional "features" subset of the OCM envelope, verbatim JSON. |  | Optional: \{\} <br /> |
| `authored` _[RawExtension](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#rawextension-runtime-pkg)_ | Authored carries the optional "authored" subset of the OCM envelope, verbatim JSON. |  | Optional: \{\} <br /> |
| `deploymentResults` _object (keys:string, values:[ComponentDeploymentResults](#componentdeploymentresults))_ | DeploymentResults aggregated from underlying ArtifactDeployments, keyed by artifact<br />component name; the value lists every result emitted by that component. Within a<br />component's list, results are unique by (name, type). |  | MaxProperties: 64 <br />Optional: \{\} <br /> |
| `artifactTypes` _[ArtifactType](#artifacttype) array_ | ArtifactTypes lists the ArtifactTypes whose deployers are expected to contribute a<br />readiness report on this VectorData. Set by core at creation time from the distinct<br />ArtifactTypes present in the vector's ArtifactDeployments. Immutable once set. |  | MaxItems: 32 <br />Optional: \{\} <br /> |


#### VectorDataStatus







_Appears in:_
- [VectorData](#vectordata)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  | Optional: \{\} <br /> |
| `deployerReports` _object (keys:string, values:[DeployerReadinessStatus](#deployerreadinessstatus))_ | DeployerReports holds each deployer's self-reported readiness, keyed by ArtifactType.<br />Deployers patch only their own key. Core reads this map to compute the aggregate Ready condition. |  | MaxProperties: 32 <br />Optional: \{\} <br /> |


#### VectorDeployment



VectorDeployment is the Schema for the vectordeployments API.

VectorDeployment represents the deployment of an immutable vector of artifacts into a specific environment or stage.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorDeployment` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[VectorDeploymentSpec](#vectordeploymentspec)_ | Spec defines the desired state of the VectorDeployment and is immutable after it has been set |  | Optional: \{\} <br /> |
| `status` _[VectorDeploymentStatus](#vectordeploymentstatus)_ |  |  |  |


#### VectorDeploymentList



VectorDeploymentList contains a list of VectorDeployment.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorDeploymentList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorDeployment](#vectordeployment) array_ |  |  |  |


#### VectorDeploymentSpec



VectorDeploymentSpec defines the desired state of a VectorDeployment.

A VectorDeployment references a deployment vector stored as an OCM ComponentVersion in an OCI registry. The vector
describes a complete, immutable set of artifacts and versions that should be deployed as a unit.
A vector must contain at most one artifact for each OCM component name. Referencing the same artifact component
more than once, including references to different versions, makes the vector invalid.

The value must always be a fully qualified OCI URL and must resolve to a valid OCM ComponentVersion. The
VectorDeployment spec is intended to be immutable. Any substantive change should result in a new VectorDeployment
instance rather than updating an existing one.



_Appears in:_
- [VectorDeployment](#vectordeployment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `vector` _string_ | Vector is a fully qualified URL pointing to an OCM ComponentVersion stored in an OCI registry. The referenced<br />component contains the deployment vector, which includes the complete list of artifacts and their versions. |  |  |


#### VectorDeploymentStatus



VectorDeploymentStatus represents the observed state of a VectorDeployment as it progresses through the
deployment lifecycle.

The lifecycle consists of:
 1. Pulling the vector from the OCI registry and parsing its contents -> VectorDownloadedCondition
 2. Creating (or re-using) one ArtifactDeployment per artifact in the vector -> ArtifactDeploymentsCreatedCondition
 3. Waiting until all ArtifactDeployments have successfully deployed -> VectorDeployedCondition
 4. Creating the VectorData CR with the resolved authored configuration + aggregated DeploymentResults; the
    runtime-specific implementor then materialises it (e.g. as a ConfigMap on Kubernetes) -> VectorDataCreatedCondition
 5. Marking the vector as ready for use once VectorData reports its own Ready=True -> VectorReadyCondition



_Appears in:_
- [VectorDeployment](#vectordeployment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | Conditions represents the current set of status conditions for this vector<br />deployment. These conditions track progress through the lifecycle stages. |  |  |
| `resolvedVectorOcm` _string_ | ResolvedVectorOcm contains the fully materialized content of the OCM ComponentVersion after it has been<br />downloaded and resolved from the OCI registry. Unlike the Spec.Vector value, which is only a reference (URL),<br />this field stores the actual resolved vector content as provided by OCM, including all artifacts and metadata.<br />It is not a reference but the inlined representation of the component version at reconciliation time. |  |  |
| `resultingVectorData` _[LocalObjectReference](#localobjectreference)_ | ResultingVectorData records the name of the VectorData object created for this VectorDeployment. The VectorData<br />CR is the contract between the vector deployment controller (which resolves the OCM payload) and the runtime-specific implementor<br />(which materialises it on the target runtime). The field is empty until step 4 of the lifecycle has produced the<br />CR. Names are stable across reconciliations. |  |  |
| `resultingArtifactDeployments` _object (keys:string, values:[LocalArtifactDeploymentReference](#localartifactdeploymentreference))_ | ResultingArtifactDeployments lists the ArtifactDeployment resources created (or re-used) for this vector. The<br />map key is the component name of the artifact as defined inside the vector. Keys remain stable across<br />reconciliations and re-creations. |  |  |
| `artifactTypes` _[ArtifactType](#artifacttype) array_ | ArtifactTypes lists the fully qualified artifact types of the resulting ArtifactDeployments. |  | Optional: \{\} <br /> |
| `deploymentResults` _object (keys:string, values:[ComponentDeploymentResults](#componentdeploymentresults))_ | DeploymentResults exposes an aggregated view of the deployment results produced<br />by all underlying ArtifactDeployments. The map key is the artifact component name;<br />the value lists every result emitted by that ArtifactDeployment. Within a component's<br />list, results are unique by (name, type). |  | MaxProperties: 64 <br /> |


#### VectorMigration



VectorMigration is the Schema for the vectormigrations API



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorMigration` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[VectorMigrationSpec](#vectormigrationspec)_ | spec defines the desired state of VectorMigration |  | Required: \{\} <br /> |
| `status` _[VectorMigrationStatus](#vectormigrationstatus)_ | status defines the observed state of VectorMigration |  | Optional: \{\} <br /> |


#### VectorMigrationList



VectorMigrationList contains a list of VectorMigration





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorMigrationList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorMigration](#vectormigration) array_ |  |  |  |


#### VectorMigrationSpec



VectorMigrationSpec defines the desired state of VectorMigration



_Appears in:_
- [VectorMigration](#vectormigration)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `stageVersion` _string_ |  |  |  |
| `vector` _string_ | Vector points to the OCM component version that contains the deployment vector for this stage. |  |  |


#### VectorMigrationStatus



VectorMigrationStatus defines the observed state of VectorMigration.



_Appears in:_
- [VectorMigration](#vectormigration)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |


#### VectorPromotion



VectorPromotion triggers a one-time execution of a promotion flow defined by a VectorPromotionConfig.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorPromotion` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[VectorPromotionSpec](#vectorpromotionspec)_ |  |  |  |
| `status` _[VectorPromotionStatus](#vectorpromotionstatus)_ |  |  |  |


#### VectorPromotionConfig



VectorPromotionConfig describes a promotion flow for a vector between a source and a target.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorPromotionConfig` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `spec` _[VectorPromotionConfigSpec](#vectorpromotionconfigspec)_ | Spec defines the desired state of the VectorPromotionConfig. |  | Optional: \{\} <br /> |
| `status` _[VectorPromotionConfigStatus](#vectorpromotionconfigstatus)_ |  |  |  |


#### VectorPromotionConfigList



VectorPromotionConfigList contains a list of VectorPromotionConfig.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorPromotionConfigList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorPromotionConfig](#vectorpromotionconfig) array_ |  |  |  |


#### VectorPromotionConfigSpec



VectorPromotionConfigSpec defines the desired state of VectorPromotionConfig.



_Appears in:_
- [VectorPromotionConfig](#vectorpromotionconfig)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `source` _[PromotionSourceReference](#promotionsourcereference)_ | Source references the resource to promote from. |  |  |
| `target` _[PromotionTargetReference](#promotiontargetreference)_ | Target references the Stage to promote to. |  |  |
| `gates` _[PromotionGate](#promotiongate) array_ | Gates declares the gates every promotion created from this config must<br />pass before it executes. The list is snapshotted into each promotion at<br />creation; later edits only affect promotions created afterwards. An<br />empty list promotes immediately. |  | MaxItems: 32 <br />Optional: \{\} <br /> |
| `keepLastPromotions` _integer_ | KeepLastPromotions keeps the newest terminal VectorPromotions per config<br />among those older than every non-terminal promotion. Cleanup of newer or<br />equal-sequence terminal promotions is deferred until older promotions finish;<br />they do not count toward this bound. With no non-terminal promotions, the<br />bound applies to all terminal promotions. A value of 0 deletes all eligible<br />terminal promotions. Non-terminal promotions are never deleted. | 10 | Minimum: 0 <br />Optional: \{\} <br /> |
| `keepOutstandingPromotions` _integer_ | KeepOutstandingPromotions bounds how many gated and not yet processed VectorPromotions are<br />retained per config; the oldest beyond the bound are set to the terminal state "Superseded".<br />A value of 0 disables the bound and retains unlimited outstanding promotions. | 10 | Minimum: 0 <br />Optional: \{\} <br /> |


#### VectorPromotionConfigStatus



VectorPromotionConfigStatus defines the observed state of VectorPromotionConfig.



_Appears in:_
- [VectorPromotionConfig](#vectorpromotionconfig)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | Conditions reports on the config itself, e.g. whether its references<br />resolve to existing resources. Promotion results are reported separately<br />in `LastPromotionConditions`. |  |  |
| `lastPromotionConditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | LastPromotionConditions contains the result of the most recent VectorPromotion execution |  |  |
| `lastSuccessfulPromotionConditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | LastSuccessfulPromotionConditions contains the result of the most recent VectorPromotion execution, that was successful |  |  |
| `sequence` _integer_ | Sequence is the monotonic counter of promotions created for this config.<br />The config reconciler increments it and stamps the value into each<br />created promotion's `spec.sequence`. |  | Optional: \{\} <br /> |


#### VectorPromotionList



VectorPromotionList contains a list of VectorPromotion.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorPromotionList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorPromotion](#vectorpromotion) array_ |  |  |  |


#### VectorPromotionSpec



VectorPromotionSpec defines the desired state of VectorPromotion.



_Appears in:_
- [VectorPromotion](#vectorpromotion)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `vectorPromotionConfigName` _string_ | VectorPromotionConfigName is the name of the VectorPromotionConfig that defines the promotion flow to execute. |  | MinLength: 1 <br /> |
| `source` _[PromotionSourceReference](#promotionsourcereference)_ | Source is a snapshot of the config's source reference at creation time,<br />recorded so a promotion is self-describing. |  |  |
| `target` _[PromotionTargetReference](#promotiontargetreference)_ | Target is a snapshot of the config's target reference at creation time.<br />Execution resolves and writes this target: approving a promotion approves<br />exactly this destination, regardless of later config edits. |  |  |
| `vector` _string_ | Vector is the concrete OCM component version reference<br />(`<registry>//<component>:<version>`) pinned when the promotion was created. |  | MinLength: 1 <br /> |
| `gates` _[PromotionGate](#promotiongate) array_ | Gates is an immutable snapshot of the config's gates at creation time.<br />The promotion does not execute until every gate has a `Satisfied` entry<br />in `status.gates`. An empty list promotes immediately. The field is<br />required: creators set an empty list rather than omitting it. |  | MaxItems: 32 <br /> |
| `sequence` _integer_ | Sequence is a monotonic ordinal assigned by the creator (the config<br />reconciler, from the config's `status.sequence`). It is the sole<br />ordering between promotions of the same config; creation timestamps<br />only have second resolution and are never consulted. |  | Minimum: 0 <br /> |


#### VectorPromotionStatus



VectorPromotionStatus defines the observed state of VectorPromotion.



_Appears in:_
- [VectorPromotion](#vectorpromotion)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ | Conditions report GatesSatisfied, TargetResolved and Succeeded. |  | Optional: \{\} <br /> |
| `startTime` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#time-v1-meta)_ | StartTime is when execution started, i.e. the promotion began writing<br />its vector to the target Stage. Set at most once. |  | Optional: \{\} <br /> |
| `completionTime` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#time-v1-meta)_ | CompletionTime is when the promotion finished (Succeeded True or False). |  | Optional: \{\} <br /> |
| `gates` _[PromotionGateStatus](#promotiongatestatus) array_ | Gates reports the state and provenance of each declared gate, keyed by<br />gate type. Entries are seeded `Pending` by the promotion controller and<br />set by the gate's writer (a gate controller or the konfidence API)<br />through `pkg/promotiongate`. A missing entry counts as `Pending`. |  | MaxItems: 32 <br />Optional: \{\} <br /> |
| `override` _[PromotionOverride](#promotionoverride)_ | Override records an operator decision that overrides the gate flow:<br />`Reject` terminally rejects the promotion, `BypassGates` lets it proceed<br />regardless of its gates (GatesSatisfied stays False with reason<br />GatesBypassed; the gate entries are left untouched). It is written only by<br />the konfidence API, at most once while the promotion waits on its gates,<br />and never cleared. |  | Optional: \{\} <br /> |
| `promotedStageRef` _[TypedObjectReference](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#typedobjectreference-v1-core)_ | PromotedStageRef records the Stage this promotion actually wrote its<br />vector to, so the promotion is self-describing even after the config<br />changed or was deleted. |  | Optional: \{\} <br /> |


#### VectorTemplate



VectorTemplate represents a template for assembling OCM components into an OCM component
that represents a vector.



_Appears in:_

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorTemplate` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[VectorTemplateSpec](#vectortemplatespec)_ | spec defines the desired state of VectorTemplate |  | Required: \{\} <br /> |
| `status` _[VectorTemplateStatus](#vectortemplatestatus)_ | status defines the observed state of VectorTemplate |  | Optional: \{\} <br /> |


#### VectorTemplateList



VectorTemplateList contains a list of VectorTemplate





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `konfidence.cloud/v1alpha1` | | |
| `kind` _string_ | `VectorTemplateList` | | |
| `kind` _string_ | Kind is a string value representing the REST resource this object represents.<br />Servers may infer this from the endpoint the client submits requests to.<br />Cannot be updated.<br />In CamelCase.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds |  | Optional: \{\} <br /> |
| `apiVersion` _string_ | APIVersion defines the versioned schema of this representation of an object.<br />Servers should convert recognized schemas to the latest internal value, and<br />may reject unrecognized values.<br />More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources |  | Optional: \{\} <br /> |
| `metadata` _[ListMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#listmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  |  |
| `items` _[VectorTemplate](#vectortemplate) array_ |  |  |  |


#### VectorTemplateReference



VectorTemplateReference holds a reference to a VectorTemplate in the same namespace,
used as the base of another VectorTemplate.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `kind` _string_ | Kind is the kind of the referenced object. Only VectorTemplate is supported for now. | VectorTemplate | Enum: [VectorTemplate] <br /> |
| `name` _string_ | Name is the name of the referenced VectorTemplate. Required. |  | MinLength: 1 <br /> |


#### VectorTemplateSpec



VectorTemplateSpec defines the desired state of VectorTemplate.
VectorTemplateSpec defines the components of which a vector is composed.
From a VectorTemplate an OCM component is created which contains the latest version of all listed components.



_Appears in:_
- [VectorTemplate](#vectortemplate)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `reconcileInterval` _[Duration](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#duration-v1-meta)_ | ReconcileInterval defines how often the assembly controller should check for drift.<br />If not set, the controller's default reconcile interval will be used. |  | Optional: \{\} <br /> |
| `uploadTarget` _string_ | UploadTarget defines the target OCM component where the assembled vector will be uploaded. |  |  |
| `base` _[VectorTemplateReference](#vectortemplatereference)_ | Base references another VectorTemplate whose most recently assembled vector<br />(status.latestVector) is used as the base for this vector's assembly. |  | Optional: \{\} <br />Optional: \{\} <br /> |
| `components` _[Component](#component) array_ | Components lists the components to be included in the vector. After references and aliases are resolved, each<br />OCM component name may occur at most once in the resulting vector. A component listed here overrides an artifact<br />with the same OCM component name inherited from Base. |  | MinItems: 1 <br /> |
| `credentials` _[Credentials](#credentials)_ | Credentials supplies credentials for OCM repositories<br />and signing/verification key material. |  | Optional: \{\} <br /> |
| `verifyArtifacts` _[Verify](#verify)_ | VerifyArtifacts lists candidate signatures evaluated against every<br />artifact pulled into the assembly. Absence disables artifact<br />verification. |  | Optional: \{\} <br /> |
| `verifyVector` _[Verify](#verify)_ | VerifyVector lists candidate signatures evaluated against any<br />vector the assembly fetches (base or pre-existing upload target).<br />Absence disables vector verification. |  | Optional: \{\} <br /> |
| `signVector` _[Sign](#sign)_ | SignVector lists signatures the controller produces on the emitted<br />vector. Absence disables signing. |  | Optional: \{\} <br /> |
| `vectorConfig` _[VectorConfig](#vectorconfig)_ |  |  | Optional: \{\} <br /> |


#### VectorTemplateStatus



VectorTemplateStatus defines the observed state of VectorTemplate.



_Appears in:_
- [VectorTemplate](#vectortemplate)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.32/#condition-v1-meta) array_ |  |  |  |
| `latestVector` _string_ | LatestVector is the concrete OCM component version of the most recently<br />assembled vector, in the form `<repository>//<component>:<version>`. It is<br />empty until the first successful assembly. |  | Optional: \{\} <br /> |


#### Verify



Verify lists candidate signatures evaluated against every fetched
descriptor. Absence on a spec disables verification.



_Appears in:_
- [VectorTemplateSpec](#vectortemplatespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `signatures` _[Signature](#signature) array_ |  |  | MinItems: 1 <br /> |
