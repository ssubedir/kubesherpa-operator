/*
Copyright 2026.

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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// ExpeditionSpec defines the desired state of Expedition.
type ExpeditionSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// KubeSherpaRef is a reference to the KubeSherpa resource this Expedition should use
	// +kubebuilder:validation:Required
	KubeSherpaRef string `json:"kubesherpaRef"`

	// Image is the container image containing the tools (e.g., "postgres:alpine")
	Image string `json:"image,omitempty"`

	// Command to run inside the pod (optional)
	Command []string `json:"command,omitempty"`

	// TTL is how long the pod should live (e.g., "1h")
	TTL string `json:"ttl,omitempty"`
}

// ExpeditionStatus defines the observed state of Expedition.
type ExpeditionStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// Pending, Active, Expired
	Phase string `json:"phase,omitempty"`

	DbUsername string `json:"dbUsername,omitempty"`

	ExpiresAt metav1.Time `json:"expiresAt,omitempty"`

	PodName string `json:"podName,omitempty"`

	// Conditions store the status of the Expedition resource
	// +patchMergeKey=type
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// Expedition is the Schema for the expeditions API.
type Expedition struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ExpeditionSpec   `json:"spec,omitempty"`
	Status ExpeditionStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ExpeditionList contains a list of Expedition.
type ExpeditionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Expedition `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Expedition{}, &ExpeditionList{})
}
