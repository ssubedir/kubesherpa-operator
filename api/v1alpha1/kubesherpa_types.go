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

// KubeSherpaSpec defines the desired state of KubeSherpa.
type KubeSherpaSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// Type of database (e.g., "postgres", "mysql"). Defaults to "postgres"
	DbType string `json:"dbType,omitempty"`

	// Hostname of the database
	DbHost string `json:"dbHost"`

	// Port number
	DbPort int `json:"dbPort"`

	// Database name to connect to (defaults to database-specific default)
	DbName string `json:"dbName,omitempty"`

	// Name of the Secret containing the SUPERUSER username/password
	// The operator reads this to create temporary users
	AdminSecretRef string `json:"adminSecretRef"`

	// How long an expedition is allowed to last (e.g., "1h")
	MaxDuration string `json:"maxDuration,omitempty"`

	// Optional: List of namespaces allowed to start an expedition to this DB
	AllowedNamespaces []string `json:"allowedNamespaces,omitempty"`

	// TLSMode controls SSL/TLS connection behavior (disable, allow, prefer, require, verify-ca, verify-full)
	// Defaults to "disable" for backward compatibility
	TLSMode string `json:"tlsMode,omitempty"`

	// Optional: Name of Secret containing CA certificate for server verification (key: ca.crt)
	// Required when tlsMode is "verify-ca" or "verify-full"
	CACertSecretRef string `json:"caCertSecretRef,omitempty"`

	// Optional: Name of Secret containing client certificate and key for mutual TLS (keys: tls.crt, tls.key)
	ClientCertSecretRef string `json:"clientCertSecretRef,omitempty"`
}

// KubeSherpaStatus defines the observed state of KubeSherpa.
type KubeSherpaStatus struct {
	// Conditions store the status of the KubeSherpa resource
	// +patchMergeKey=type
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// KubeSherpa is the Schema for the kubesherpas API.
type KubeSherpa struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   KubeSherpaSpec   `json:"spec,omitempty"`
	Status KubeSherpaStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KubeSherpaList contains a list of KubeSherpa.
type KubeSherpaList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []KubeSherpa `json:"items"`
}

func init() {
	SchemeBuilder.Register(&KubeSherpa{}, &KubeSherpaList{})
}
